"""Read access to the trend tables (filled by analytics.trends.build)."""

from __future__ import annotations

from datetime import date
from typing import Any, Protocol

from psycopg.rows import dict_row
from psycopg_pool import AsyncConnectionPool


class TrendRepo(Protocol):
    async def weeks(self) -> list[dict[str, Any]]: ...
    async def last_run(self) -> dict[str, Any] | None: ...
    async def top_skills(
        self, week: date, cohort: str, family: str, level: str, category: str | None, limit: int
    ) -> tuple[int, list[dict[str, Any]]]: ...
    async def skill(self, skill_id: str) -> dict[str, Any] | None: ...
    async def skill_series(
        self, skill_id: str, family: str, level: str
    ) -> list[dict[str, Any]]: ...
    async def skill_breakdown(self, skill_id: str, week: date, by: str) -> list[dict[str, Any]]: ...
    async def related(
        self, skill_id: str, week: date, order: str, min_roles: int, limit: int
    ) -> list[dict[str, Any]]: ...
    async def top_companies(
        self, skill_id: str, week: date, limit: int
    ) -> list[dict[str, Any]]: ...
    async def posting_age(
        self, skill_id: str, family: str, recent_from: date
    ) -> dict[str, Any] | None: ...
    async def growth(
        self,
        weeks: list[date],
        family: str,
        level: str,
        min_roles: int,
        limit: int,
        direction: str = "up",
        mix_families: list[str] | None = None,
    ) -> list[dict[str, Any]]: ...
    async def companies(self, q: str, week: date, limit: int) -> list[dict[str, Any]]: ...
    async def company_stack(
        self, company_id: int, week: date, limit: int
    ) -> dict[str, Any] | None: ...
    async def network(
        self, week: date, nodes: int, min_lift: float, min_roles: int
    ) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]: ...
    async def adjacency(self, week: date, known: list[str]) -> list[dict[str, Any]]: ...


class PgTrendRepo:
    def __init__(self, pool: AsyncConnectionPool):
        self.pool = pool

    async def _all(self, sql: str, params: dict[str, Any] | None = None) -> list[dict[str, Any]]:
        async with self.pool.connection() as conn, conn.cursor(row_factory=dict_row) as cur:
            await cur.execute(sql, params)
            return await cur.fetchall()

    async def _one(self, sql: str, params: dict[str, Any] | None = None) -> dict[str, Any] | None:
        rows = await self._all(sql, params)
        return rows[0] if rows else None

    async def weeks(self):
        return await self._all(
            """SELECT week,
                      max(roles) FILTER (WHERE cohort = 'open') AS open_roles,
                      max(roles) FILTER (WHERE cohort = 'new')  AS new_roles
               FROM skills.weekly_totals WHERE family = 'tech' AND level = 'all'
               GROUP BY week ORDER BY week"""
        )

    async def last_run(self):
        return await self._one(
            "SELECT built_at, taxonomy, duration_ms FROM skills.trend_runs ORDER BY id DESC LIMIT 1"
        )

    async def top_skills(self, week, cohort, family, level, category, limit):
        total = await self._one(
            """SELECT roles FROM skills.weekly_totals
               WHERE week = %(week)s AND cohort = %(cohort)s AND family = %(family)s
                 AND level = %(level)s""",
            locals(),
        )
        rows = await self._all(
            """SELECT s.id, s.name, s.category, w.roles, w.share, w.companies,
                      w.roles_required::real / w.roles AS required_share,
                      p.share AS prev_share
               FROM skills.skill_weekly_stats w
               JOIN skills.skills s ON s.id = w.skill_id
               LEFT JOIN skills.skill_weekly_stats p
                 ON p.skill_id = w.skill_id AND p.week = w.week - 7 AND p.cohort = w.cohort
                AND p.family = w.family AND p.level = w.level
               WHERE w.week = %(week)s AND w.cohort = %(cohort)s AND w.family = %(family)s
                 AND w.level = %(level)s
                 AND (%(category)s::text IS NULL OR s.category = %(category)s)
               ORDER BY w.share DESC, s.name LIMIT %(limit)s""",
            locals(),
        )
        return (total["roles"] if total else 0), rows

    async def skill(self, skill_id):
        return await self._one(
            """SELECT s.id, s.name, s.category, c.name AS category_name, s.parent_id
               FROM skills.skills s JOIN skills.categories c ON c.id = s.category
               WHERE s.id = %(skill_id)s""",
            locals(),
        )

    async def skill_series(self, skill_id, family, level):
        return await self._all(
            """SELECT t.week, t.cohort, t.roles AS total_roles,
                      coalesce(w.roles, 0) AS roles, coalesce(w.share, 0) AS share
               FROM skills.weekly_totals t
               LEFT JOIN skills.skill_weekly_stats w
                 ON w.week = t.week AND w.cohort = t.cohort AND w.family = t.family
                AND w.level = t.level AND w.skill_id = %(skill_id)s
               WHERE t.family = %(family)s AND t.level = %(level)s
               ORDER BY t.cohort, t.week""",
            locals(),
        )

    async def skill_breakdown(self, skill_id, week, by):
        # by = 'family' (all levels) or 'level' (tech roles)
        where = (
            "t.level = 'all' AND t.family <> 'tech'"
            if by == "family"
            else "t.family = 'tech' AND t.level <> 'all'"
        )
        return await self._all(
            f"""SELECT t.{by} AS key, t.roles AS total_roles,
                       coalesce(w.roles, 0) AS roles, coalesce(w.share, 0) AS share
                FROM skills.weekly_totals t
                LEFT JOIN skills.skill_weekly_stats w
                  ON w.week = t.week AND w.cohort = t.cohort AND w.family = t.family
                 AND w.level = t.level AND w.skill_id = %(skill_id)s
                WHERE t.week = %(week)s AND t.cohort = 'open' AND {where}
                ORDER BY share DESC""",
            {"skill_id": skill_id, "week": week},
        )

    async def related(self, skill_id, week, order, min_roles, limit):
        # order: 'lift' (distinctive companions) or 'conditional' (P(other | skill))
        key = "lift" if order == "lift" else "p_other"
        return await self._all(
            f"""SELECT o.id, o.name, o.category, x.roles, x.lift, x.p_other, x.p_back
                FROM (
                    SELECT skill_b AS other, roles, lift,
                           p_b_given_a AS p_other, p_a_given_b AS p_back
                    FROM skills.skill_cooccurrence WHERE week = %(week)s AND skill_a = %(skill_id)s
                    UNION ALL
                    SELECT skill_a, roles, lift, p_a_given_b, p_b_given_a
                    FROM skills.skill_cooccurrence WHERE week = %(week)s AND skill_b = %(skill_id)s
                ) x
                JOIN skills.skills o ON o.id = x.other
                WHERE x.roles >= %(min_roles)s
                ORDER BY x.{key} DESC LIMIT %(limit)s""",
            locals(),
        )

    async def top_companies(self, skill_id, week, limit):
        return await self._all(
            """SELECT c.id, c.name, p.roles, p.share
               FROM skills.company_skill_profile p
               JOIN ingestion.companies c ON c.id = p.company_id
               WHERE p.week = %(week)s AND p.skill_id = %(skill_id)s
               ORDER BY p.roles DESC, p.share DESC LIMIT %(limit)s""",
            locals(),
        )

    async def posting_age(self, skill_id, family, recent_from):
        return await self._one(
            """WITH t AS (
                   SELECT sum(roles) FILTER (WHERE month >= %(recent_from)s) AS recent_total,
                          sum(roles) FILTER (WHERE month <  %(recent_from)s) AS older_total
                   FROM skills.monthly_cohort_totals WHERE family = %(family)s),
               s AS (
                   SELECT sum(roles) FILTER (WHERE month >= %(recent_from)s) AS recent,
                          sum(roles) FILTER (WHERE month <  %(recent_from)s) AS older
                   FROM skills.skill_monthly_cohorts
                   WHERE family = %(family)s AND skill_id = %(skill_id)s)
               SELECT coalesce(s.recent, 0) AS recent_roles, t.recent_total,
                      coalesce(s.older, 0) AS older_roles, t.older_total
               FROM t, s""",
            locals(),
        )

    async def growth(
        self, weeks, family, level, min_roles, limit, direction="up", mix_families=None
    ):
        """OLS slope of a skill's weekly share over the given full weeks.

        With mix_families (for family='tech'), the weekly share is
        family-mix standardized: each family's own share, weighted by that
        family's average weight over the window, so a shift in which
        families are hiring does not read as a change in skill demand.
        A week where the skill is absent counts as share 0.
        """
        params = {
            "weeks": weeks,
            "first": weeks[0],
            "family": family,
            "level": level,
            "families": mix_families or [],
            "min_roles": min_roles,
            "limit": limit,
        }
        if mix_families:
            series = """
                tot AS (
                    SELECT t.week, t.family, t.roles::float8 AS roles FROM skills.weekly_totals t
                    WHERE t.cohort = 'open' AND t.level = %(level)s
                      AND t.week = ANY (%(weeks)s) AND t.family = ANY (%(families)s)),
                wt AS (
                    SELECT family, avg(frac) AS w
                    FROM (SELECT family, roles / sum(roles) OVER (PARTITION BY week) AS frac
                          FROM tot) f
                    GROUP BY family),
                cand AS (
                    SELECT DISTINCT skill_id FROM skills.skill_weekly_stats
                    WHERE cohort = 'open' AND level = %(level)s
                      AND week = ANY (%(weeks)s) AND family = ANY (%(families)s)),
                series AS (
                    SELECT c.skill_id, wk.week,
                           sum(wt.w * coalesce(st.share, 0)) AS share,
                           sum(coalesce(st.roles, 0))        AS roles
                    FROM cand c CROSS JOIN wk CROSS JOIN wt
                    LEFT JOIN skills.skill_weekly_stats st
                      ON st.skill_id = c.skill_id AND st.week = wk.week AND st.family = wt.family
                     AND st.level = %(level)s AND st.cohort = 'open'
                    GROUP BY c.skill_id, wk.week)"""
        else:
            series = """
                cand AS (
                    SELECT DISTINCT skill_id FROM skills.skill_weekly_stats
                    WHERE cohort = 'open' AND family = %(family)s AND level = %(level)s
                      AND week = ANY (%(weeks)s)),
                series AS (
                    SELECT c.skill_id, wk.week,
                           coalesce(st.share, 0) AS share, coalesce(st.roles, 0) AS roles
                    FROM cand c CROSS JOIN wk
                    LEFT JOIN skills.skill_weekly_stats st
                      ON st.skill_id = c.skill_id AND st.week = wk.week AND st.family = %(family)s
                     AND st.level = %(level)s AND st.cohort = 'open')"""
        order = "ASC" if direction == "down" else "DESC"
        x = "(x.week - %(first)s) / 7.0"
        return await self._all(
            f"""WITH wk AS (SELECT unnest(%(weeks)s::date[]) AS week),
                {series}
                SELECT s.id, s.name, s.category,
                       regr_slope(x.share, {x})                     AS slope,
                       regr_r2(x.share, {x})                        AS r2,
                       (array_agg(x.share ORDER BY x.week))[1]      AS first_share,
                       (array_agg(x.share ORDER BY x.week DESC))[1] AS last_share,
                       (array_agg(x.roles ORDER BY x.week DESC))[1] AS last_roles,
                       array_agg(x.share ORDER BY x.week)           AS points,
                       count(*) AS weeks
                FROM series x JOIN skills.skills s ON s.id = x.skill_id
                GROUP BY s.id, s.name, s.category
                HAVING min(x.roles) >= %(min_roles)s AND regr_slope(x.share, {x}) IS NOT NULL
                ORDER BY slope {order}, s.id LIMIT %(limit)s""",
            params,
        )

    async def companies(self, q, week, limit):
        return await self._all(
            """SELECT c.id, c.name, count(*) AS skills, max(p.roles) AS top_skill_roles
               FROM ingestion.companies c
               JOIN skills.company_skill_profile p ON p.company_id = c.id AND p.week = %(week)s
               WHERE c.name ILIKE '%%' || %(q)s || '%%'
               GROUP BY c.id, c.name ORDER BY c.name LIMIT %(limit)s""",
            locals(),
        )

    async def company_stack(self, company_id, week, limit):
        company = await self._one(
            "SELECT id, name, ats FROM ingestion.companies WHERE id = %(company_id)s", locals()
        )
        if company is None:
            return None
        skills = await self._all(
            """SELECT s.id, s.name, s.category, p.roles, p.share
               FROM skills.company_skill_profile p JOIN skills.skills s ON s.id = p.skill_id
               WHERE p.week = %(week)s AND p.company_id = %(company_id)s
               ORDER BY p.share DESC, s.name LIMIT %(limit)s""",
            locals(),
        )
        return {**company, "skills": skills}

    async def network(self, week, nodes, min_lift, min_roles):
        """The most-demanded tech skills of a week and every co-occurrence
        edge among them that clears the lift and support floors."""
        top = await self._all(
            """SELECT s.id, s.name, s.category, w.roles, w.share
               FROM skills.skill_weekly_stats w JOIN skills.skills s ON s.id = w.skill_id
               WHERE w.week = %(week)s AND w.cohort = 'open' AND w.family = 'tech'
                 AND w.level = 'all'
               ORDER BY w.share DESC, s.id LIMIT %(nodes)s""",
            {"week": week, "nodes": nodes},
        )
        ids = [n["id"] for n in top]
        edges = await self._all(
            """SELECT skill_a AS source, skill_b AS target, roles, lift
               FROM skills.skill_cooccurrence
               WHERE week = %(week)s AND skill_a = ANY (%(ids)s) AND skill_b = ANY (%(ids)s)
                 AND lift >= %(min_lift)s AND roles >= %(min_roles)s
               ORDER BY lift DESC""",
            {"week": week, "ids": ids, "min_lift": min_lift, "min_roles": min_roles},
        )
        return top, edges

    async def adjacency(self, week, known):
        """For every skill co-occurring with one the user knows: the largest
        P(skill | known skill) and which known skill gives it."""
        if not known:
            return []
        return await self._all(
            """WITH pairs AS (
                   SELECT skill_b AS skill, skill_a AS via, p_b_given_a AS p
                   FROM skills.skill_cooccurrence
                   WHERE week = %(week)s AND skill_a = ANY (%(known)s)
                   UNION ALL
                   SELECT skill_a, skill_b, p_a_given_b
                   FROM skills.skill_cooccurrence
                   WHERE week = %(week)s AND skill_b = ANY (%(known)s))
               SELECT DISTINCT ON (p.skill) p.skill AS skill_id, p.p, k.name AS via
               FROM pairs p JOIN skills.skills k ON k.id = p.via
               ORDER BY p.skill, p.p DESC""",
            {"week": week, "known": known},
        )
