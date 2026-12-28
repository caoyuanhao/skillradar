"""Trend build SQL against a real database (skipped without TEST_DATABASE_URL).

Runs inside one transaction that is rolled back, so the test database is
left as it was. The schema comes from the ingestion migrations (the Go
store tests create it).
"""

import os
from datetime import UTC, date, datetime

import psycopg
import pytest

from analytics.trends.build import build_week

URL = os.environ.get("TEST_DATABASE_URL", "").replace("postgres://", "postgresql://", 1)
pytestmark = pytest.mark.skipif(
    not URL.split("?")[0].endswith("_test"), reason="needs TEST_DATABASE_URL (a *_test database)"
)


def ts(day: int, hour: int = 10) -> datetime:
    return datetime(2026, 11, day, hour, tzinfo=UTC)


@pytest.fixture
def conn():
    with psycopg.connect(URL) as c:
        c.execute("TRUNCATE ingestion.companies CASCADE")
        yield c
        c.rollback()


def company(conn, name: str, syncs: list[tuple[str, datetime]]) -> int:
    (cid,) = conn.execute(
        "INSERT INTO ingestion.companies (name, ats, board_token) VALUES (%s, 'greenhouse', %s)"
        " RETURNING id",
        (name, name.lower()),
    ).fetchone()
    for status, at in syncs:
        conn.execute(
            "INSERT INTO ingestion.sync_runs (company_id, trigger, status, started_at, finished_at)"
            " VALUES (%s, 'scheduled', %s, %s, %s)",
            (cid, status, at, at),
        )
    return cid


def job(conn, cid: int, title: str, first_seen: datetime) -> None:
    (jid,) = conn.execute(
        "INSERT INTO ingestion.jobs (company_id, external_id, title, content_hash,"
        " first_seen_at, last_seen_at, last_checked_at) VALUES (%s, %s, %s, 'h', %s, %s, %s)"
        " RETURNING id",
        (cid, title, title, first_seen, first_seen, first_seen),
    ).fetchone()
    (vid,) = conn.execute(
        "INSERT INTO ingestion.job_versions (job_id, version_no, content_hash, title, location,"
        " description_text, description_html, captured_at) VALUES (%s, 1, 'h', %s, '', '', '', %s)"
        " RETURNING id",
        (jid, title, first_seen),
    ).fetchone()
    conn.execute(
        "INSERT INTO skills.job_profiles (job_version_id, job_id, company_id, level, family,"
        " is_tech, level_rule, family_rule, skill_count, boilerplate_dropped, taxonomy_version,"
        " extracted_at)"
        " VALUES (%s, %s, %s, 'mid', 'software', true, 'r', 'r', 0, 0, 't', now())",
        (vid, jid, cid),
    )


def tech_roles(conn, week: date, cohort: str) -> int:
    row = conn.execute(
        "SELECT roles FROM skills.weekly_totals"
        " WHERE week = %s AND cohort = %s AND family = 'tech' AND level = 'all'",
        (week, cohort),
    ).fetchone()
    return row[0] if row else 0


def test_backlog_of_a_company_added_later_is_not_new(conn):
    # tracked since 11-10; the week under test starts Monday 11-23
    early = company(conn, "Early", [("ok", ts(10))])
    job(conn, early, "backend engineer", ts(10))  # backlog of the first week
    job(conn, early, "data engineer", ts(24))  # posted later: new

    # added on 11-25: its whole board was already posted before we looked
    late = company(conn, "Late", [("ok", ts(25))])
    job(conn, late, "ml engineer", ts(25))
    job(conn, late, "sre", ts(25))
    job(conn, late, "frontend engineer", ts(26))  # appeared after the first sync: new

    # first sync failed, the first good one on 11-25 found the backlog
    flaky = company(conn, "Flaky", [("error", ts(24)), ("ok", ts(25, 12))])
    job(conn, flaky, "platform engineer", ts(25, 12))

    week = date(2026, 11, 23)
    build_week(conn, week, ts(10))
    assert tech_roles(conn, week, "open") == 6
    assert tech_roles(conn, week, "new") == 2  # data engineer, frontend engineer
