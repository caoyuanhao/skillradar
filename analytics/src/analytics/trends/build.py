"""Build the trend tables (schema: ingestion migration 00004_trends.sql).

    uv run python -m analytics.trends.build            # every week since tracking began
    uv run python -m analytics.trends.build --weeks 1  # only the current week
    uv run python -m analytics.trends.build --weeks 2 --every-hours 6   # service mode

Idempotent: each week is deleted and rebuilt in one transaction. A periodic
run keeps recent weeks fresh; when the taxonomy changed since the last run
(the corpus was re-extracted), every week is rebuilt. While a re-extraction
is still running, the build waits so it never publishes a corpus that is
half old taxonomy, half new.

Counting unit is a role (company + normalized title); see the migration.
"""

from __future__ import annotations

import argparse
import os
import sys
import time
from datetime import UTC, date, datetime, timedelta

import psycopg

from ..skill_discovery.run import REPO, load_dotenv

# Minimum support for stored co-occurrence pairs and company stacks.
MIN_PAIR_ROLES = 15
MIN_COMPANY_ROLES = 3

# The taxonomy the extractor loaded last, and how many profiles still carry
# another one (a re-extraction in progress). Versions not yet extracted at
# all are normal lag and do not count.
TAXONOMY_SQL = """
SELECT version, loaded_at FROM skills.taxonomy_versions ORDER BY loaded_at DESC LIMIT 1
"""
PENDING_SQL = """
SELECT count(*) FROM (
    SELECT 1 FROM skills.job_profiles WHERE taxonomy_version <> %(taxonomy)s LIMIT 10000
) s
"""
# A re-extraction still unfinished after this long is treated as stuck:
# trends built on mixed data beat trends that never refresh.
STUCK_AFTER = timedelta(hours=24)
# How soon a deferred build tries again in service mode.
RETRY_DEFERRED = timedelta(minutes=10)

# Roles for one week: the latest version of every job open at any time
# during [start, end), collapsed to (company, normalized title).
#
# A role is 'new' when first seen this week and after its company's first
# successful sync: whatever that sync found was already posted before we
# looked (the backlog), whenever the company was added. first_seen_at of
# those jobs equals that sync's finished_at. The first tracked week is never
# 'new' (it is partial).
ROLES_SQL = """
CREATE TEMP TABLE w_baseline ON COMMIT DROP AS
SELECT company_id, min(finished_at) AS first_sync
FROM ingestion.sync_runs WHERE status <> 'error'
GROUP BY company_id;

CREATE TEMP TABLE w_versions ON COMMIT DROP AS
SELECT DISTINCT ON (j.id)
       j.id AS job_id, j.company_id,
       lower(btrim(regexp_replace(j.title, '\\s+', ' ', 'g'))) AS title,
       v.id AS version_id, j.first_seen_at
FROM ingestion.jobs j
JOIN ingestion.job_versions v ON v.job_id = j.id AND v.captured_at < %(end)s
WHERE j.first_seen_at < %(end)s
  AND (j.closed_at IS NULL OR j.closed_at >= %(start)s)
ORDER BY j.id, v.version_no DESC;

CREATE TEMP TABLE w_roles ON COMMIT DROP AS
SELECT row_number() OVER () AS role_id, r.*
FROM (
    SELECT w.company_id, w.title,
           mode() WITHIN GROUP (ORDER BY p.family) AS family,
           mode() WITHIN GROUP (ORDER BY p.level)  AS level,
           bool_or(p.is_tech)                      AS is_tech,
           min(w.first_seen_at) >= %(start)s AND %(start)s > %(tracking_start)s
               AND min(w.first_seen_at) > coalesce(b.first_sync, '-infinity') AS is_new,
           array_agg(w.version_id)                 AS versions
    FROM w_versions w
    JOIN skills.job_profiles p ON p.job_version_id = w.version_id
    LEFT JOIN w_baseline b ON b.company_id = w.company_id
    GROUP BY w.company_id, w.title, b.first_sync
) r;
ANALYZE w_roles;

CREATE TEMP TABLE w_role_skills ON COMMIT DROP AS
SELECT r.role_id, s.skill_id,
       max(CASE s.requirement WHEN 'required' THEN 3 WHEN 'preferred' THEN 2 ELSE 1 END) AS rank
FROM w_roles r
CROSS JOIN LATERAL unnest(r.versions) AS v(id)
JOIN skills.job_skills s ON s.job_version_id = v.id
GROUP BY r.role_id, s.skill_id;
CREATE INDEX ON w_role_skills (role_id);
ANALYZE w_role_skills;

-- Each role counts in its own family and level, the 'all' level, and (if
-- technical) the 'tech' family.
CREATE TEMP TABLE w_dims ON COMMIT DROP AS
SELECT r.role_id, r.company_id, r.is_new, r.is_tech, d.family, d.level
FROM w_roles r,
LATERAL (VALUES (r.family, r.level), (r.family, 'all'),
                (CASE WHEN r.is_tech THEN 'tech' END, r.level),
                (CASE WHEN r.is_tech THEN 'tech' END, 'all')) AS d(family, level)
WHERE d.family IS NOT NULL;
ANALYZE w_dims;
"""

WEEK_SQL = """
DELETE FROM skills.weekly_totals      WHERE week = %(week)s;
DELETE FROM skills.skill_weekly_stats WHERE week = %(week)s;
DELETE FROM skills.skill_cooccurrence WHERE week = %(week)s;
DELETE FROM skills.company_skill_profile WHERE week = %(week)s;

INSERT INTO skills.weekly_totals (week, cohort, family, level, roles, companies)
SELECT %(week)s, c.cohort, d.family, d.level, count(*), count(DISTINCT d.company_id)
FROM w_dims d, LATERAL (VALUES ('open'), (CASE WHEN d.is_new THEN 'new' END)) AS c(cohort)
WHERE c.cohort IS NOT NULL
GROUP BY c.cohort, d.family, d.level;

INSERT INTO skills.skill_weekly_stats
    (week, cohort, family, level, skill_id, roles, roles_required, companies, share)
SELECT %(week)s, c.cohort, d.family, d.level, s.skill_id,
       count(*), count(*) FILTER (WHERE s.rank = 3), count(DISTINCT d.company_id),
       count(*)::real / t.roles
FROM w_dims d
JOIN w_role_skills s ON s.role_id = d.role_id
CROSS JOIN LATERAL (VALUES ('open'), (CASE WHEN d.is_new THEN 'new' END)) AS c(cohort)
JOIN skills.weekly_totals t
  ON t.week = %(week)s AND t.cohort = c.cohort AND t.family = d.family AND t.level = d.level
WHERE c.cohort IS NOT NULL
GROUP BY c.cohort, d.family, d.level, s.skill_id, t.roles;

-- Co-occurrence over open tech roles.
WITH tech AS (
    SELECT s.role_id, s.skill_id FROM w_role_skills s
    JOIN w_roles r ON r.role_id = s.role_id WHERE r.is_tech
),
n AS (SELECT count(DISTINCT role_id)::float8 AS n FROM tech),
single AS (SELECT skill_id, count(*)::float8 AS c FROM tech GROUP BY skill_id),
pairs AS (
    SELECT a.skill_id AS skill_a, b.skill_id AS skill_b, count(*)::float8 AS c
    FROM tech a JOIN tech b ON a.role_id = b.role_id AND a.skill_id < b.skill_id
    GROUP BY 1, 2 HAVING count(*) >= %(min_pair)s
)
INSERT INTO skills.skill_cooccurrence
    (week, skill_a, skill_b, roles, lift, pmi, p_b_given_a, p_a_given_b)
SELECT %(week)s, p.skill_a, p.skill_b, p.c,
       p.c * n.n / (sa.c * sb.c), ln(p.c * n.n / (sa.c * sb.c)) / ln(2),
       p.c / sa.c, p.c / sb.c
FROM pairs p
JOIN single sa ON sa.skill_id = p.skill_a
JOIN single sb ON sb.skill_id = p.skill_b
CROSS JOIN n;

-- Company stacks over open tech roles.
WITH tech_roles AS (
    SELECT company_id, count(*) AS n FROM w_roles WHERE is_tech
    GROUP BY company_id HAVING count(*) >= %(min_company)s
)
INSERT INTO skills.company_skill_profile (week, company_id, skill_id, roles, share)
SELECT %(week)s, r.company_id, s.skill_id, count(*), count(*)::real / t.n
FROM w_roles r
JOIN tech_roles t ON t.company_id = r.company_id
JOIN w_role_skills s ON s.role_id = r.role_id
WHERE r.is_tech
GROUP BY r.company_id, s.skill_id, t.n;
"""

# Published-month cohorts over current versions of every tracked job.
COHORT_SQL = """
DELETE FROM skills.skill_monthly_cohorts;
DELETE FROM skills.monthly_cohort_totals;

CREATE TEMP TABLE c_roles ON COMMIT DROP AS
SELECT row_number() OVER () AS role_id, r.*
FROM (
    SELECT j.company_id,
           lower(btrim(regexp_replace(j.title, '\\s+', ' ', 'g'))) AS title,
           date_trunc('month', min(j.source_published_at))::date AS month,
           mode() WITHIN GROUP (ORDER BY p.family) AS family,
           bool_or(p.is_tech) AS is_tech,
           array_agg(v.id) AS versions
    FROM ingestion.jobs j
    JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
    JOIN skills.job_profiles p ON p.job_version_id = v.id
    WHERE j.source_published_at IS NOT NULL
    GROUP BY 1, 2
) r;
ANALYZE c_roles;

CREATE TEMP TABLE c_dims ON COMMIT DROP AS
SELECT r.role_id, r.month, d.family
FROM c_roles r,
LATERAL (VALUES (r.family), (CASE WHEN r.is_tech THEN 'tech' END)) AS d(family)
WHERE d.family IS NOT NULL;
ANALYZE c_dims;

INSERT INTO skills.monthly_cohort_totals (month, family, roles)
SELECT month, family, count(*) FROM c_dims GROUP BY 1, 2;

CREATE TEMP TABLE c_role_skills ON COMMIT DROP AS
SELECT DISTINCT r.role_id, s.skill_id
FROM c_roles r
CROSS JOIN LATERAL unnest(r.versions) AS v(id)
JOIN skills.job_skills s ON s.job_version_id = v.id;
CREATE INDEX ON c_role_skills (role_id);
ANALYZE c_role_skills;

INSERT INTO skills.skill_monthly_cohorts (month, family, skill_id, roles, companies, share)
SELECT d.month, d.family, s.skill_id, count(*), count(DISTINCT r.company_id),
       count(*)::real / t.roles
FROM c_dims d
JOIN c_roles r ON r.role_id = d.role_id
JOIN c_role_skills s ON s.role_id = d.role_id
JOIN skills.monthly_cohort_totals t ON t.month = d.month AND t.family = d.family
GROUP BY d.month, d.family, s.skill_id, t.roles;
"""


def run(conn: psycopg.Connection, script: str, params: dict | None = None) -> None:
    """Execute a multi-statement script one statement at a time (server-side
    parameter binding allows one statement per call)."""
    for stmt in script.split(";\n"):
        code = [line for line in stmt.splitlines() if not line.strip().startswith("--")]
        if any(line.strip() for line in code):
            conn.execute(stmt, params)


def monday(d: date) -> date:
    return d - timedelta(days=d.weekday())


def week_bounds(week: date) -> tuple[datetime, datetime]:
    start = datetime(week.year, week.month, week.day, tzinfo=UTC)
    return start, start + timedelta(days=7)


# Earliest moment whose weeks changed since `since`: jobs whose closing was
# recorded since then (closed_at is the last sighting, often in a week that
# was already built; deactivated boards and expired empty guards close jobs
# weeks back), and versions profiled since then (extraction catching up).
DIRTY_SQL = """
SELECT least(
    (SELECT min(closed_at) FROM ingestion.jobs
     WHERE status = 'CLOSED' AND last_checked_at >= %(since)s),
    (SELECT min(v.captured_at) FROM skills.job_profiles p
     JOIN ingestion.job_versions v ON v.id = p.job_version_id
     WHERE p.extracted_at >= %(since)s))
"""


def weeks_to_build(
    weeks: list[date], last_weeks: int, rebuild_all: bool, dirty_from: datetime | None
) -> list[date]:
    """All weeks, or the last N plus every week from the earliest dirty one.

    Week start <= the dirty moment < next week start, so its week is the
    first one whose numbers can differ."""
    if rebuild_all or not last_weeks:
        return weeks
    recent = set(weeks[-last_weeks:])
    first_dirty = monday(dirty_from.astimezone(UTC).date()) if dirty_from else None
    return [w for w in weeks if w in recent or (first_dirty is not None and w >= first_dirty)]


def should_defer(pending: int, built_before: bool, loaded_at: datetime, now: datetime) -> bool:
    """Wait for a re-extraction to finish, unless there is nothing to show
    yet (first build) or it looks stuck."""
    return pending > 0 and built_before and now - loaded_at < STUCK_AFTER


def build_week(conn: psycopg.Connection, week: date, tracking_start: datetime) -> int:
    start, end = week_bounds(week)
    with conn.transaction():
        run(conn, ROLES_SQL, {"start": start, "end": end, "tracking_start": tracking_start})
        run(
            conn,
            WEEK_SQL,
            {"week": week, "min_pair": MIN_PAIR_ROLES, "min_company": MIN_COMPANY_ROLES},
        )
        (roles,) = conn.execute("SELECT count(*) FROM w_roles").fetchone()
    return roles


def build_cohorts(conn: psycopg.Connection) -> None:
    with conn.transaction():
        run(conn, COHORT_SQL)


def build_all(db: str, last_weeks: int, cohorts: bool) -> bool:
    """One build. Rebuilds every week when the taxonomy changed since the
    last run (the corpus was re-extracted), otherwise the last N weeks plus
    older weeks that changed since the previous run (see DIRTY_SQL).
    Returns False when it waited for a re-extraction instead of building."""
    t0 = time.monotonic()
    with psycopg.connect(db, autocommit=True) as conn:
        (tracking_start,) = conn.execute("SELECT min(first_seen_at) FROM ingestion.jobs").fetchone()
        taxonomy, loaded_at = conn.execute(TAXONOMY_SQL).fetchone()
        (pending,) = conn.execute(PENDING_SQL, {"taxonomy": taxonomy}).fetchone()
        # since: when the previous run started, minus a margin for
        # transactions that were in flight while it read
        prev = conn.execute(
            "SELECT taxonomy, built_at - make_interval(secs => duration_ms / 1000.0)"
            " - interval '10 minutes' FROM skills.trend_runs ORDER BY id DESC LIMIT 1"
        ).fetchone()
        if should_defer(pending, prev is not None, loaded_at, datetime.now(UTC)):
            more = "+" if pending >= 10000 else ""
            print(
                f"re-extraction to taxonomy {taxonomy} in progress ({pending:,}{more} profiles"
                " still on an older one); keeping the last build",
                flush=True,
            )
            return False
        if pending:
            print(f"warning: {pending:,} profiles still on an older taxonomy", flush=True)
        first = monday(tracking_start.astimezone(UTC).date())
        current = monday(datetime.now(UTC).date())
        weeks = []
        w = first
        while w <= current:
            weeks.append(w)
            w += timedelta(days=7)
        rebuild_all = prev is None or prev[0] != taxonomy
        dirty_from = None
        if last_weeks and not rebuild_all:
            (dirty_from,) = conn.execute(DIRTY_SQL, {"since": prev[1]}).fetchone()
        weeks = weeks_to_build(weeks, last_weeks, rebuild_all, dirty_from)
        if dirty_from is not None and len(weeks) > last_weeks:
            print(f"older weeks changed since the last run: from {weeks[0]}", flush=True)
        total = 0
        for w in weeks:
            ts = time.monotonic()
            total = build_week(conn, w, tracking_start)
            print(f"week {w}: {total:,} roles ({time.monotonic() - ts:.1f}s)", flush=True)
        if cohorts:
            ts = time.monotonic()
            build_cohorts(conn)
            print(f"published-month cohorts ({time.monotonic() - ts:.1f}s)", flush=True)
        ms = int((time.monotonic() - t0) * 1000)
        conn.execute(
            "INSERT INTO skills.trend_runs (weeks, taxonomy, roles, duration_ms)"
            " VALUES (%s, %s, %s, %s)",
            (weeks, taxonomy, total, ms),
        )
    print(f"done in {ms / 1000:.1f}s", flush=True)
    return True


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    ap.add_argument("--weeks", type=int, default=0, help="rebuild only the last N weeks (0 = all)")
    ap.add_argument("--no-cohorts", action="store_true", help="skip the published-month cohorts")
    ap.add_argument(
        "--every-hours",
        type=float,
        default=0,
        help="keep running and rebuild at this interval (service mode)",
    )
    args = ap.parse_args(argv)

    load_dotenv(REPO / ".env")
    db = os.environ.get(
        "DATABASE_URL", "postgresql://skillradar:skillradar@localhost:5432/skillradar"
    )
    db = db.replace("postgres://", "postgresql://", 1)

    if not args.every_hours:
        build_all(db, args.weeks, not args.no_cohorts)
        return 0
    while True:
        wait = args.every_hours * 3600
        try:
            if not build_all(db, args.weeks, not args.no_cohorts):
                wait = min(wait, RETRY_DEFERRED.total_seconds())
        except psycopg.Error as e:  # keep the service alive; the next run retries
            print(f"build failed: {type(e).__name__}: {e}", file=sys.stderr, flush=True)
        time.sleep(wait)


if __name__ == "__main__":
    sys.exit(main())
