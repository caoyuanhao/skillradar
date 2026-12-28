"""OA index: counting the source, the committed file, and loading it."""

import csv
import datetime as dt
import json
import os
import re
from pathlib import Path

import psycopg
import pytest

from analytics.oa import index as oa

ROOT = Path(__file__).resolve().parents[2]
MIGRATIONS = ROOT / "core-api/src/main/resources/db/migration"
TAGS = set(
    re.findall(
        r"\('([a-z0-9-]+)',\s+'", (MIGRATIONS / "V7__problem_bank.sql").read_text(encoding="utf-8")
    )
)
URL = os.environ.get("TEST_DATABASE_URL", "").replace("postgres://", "postgresql://", 1)


def question(slug, topics=(), kind="algorithm", tags=(), url_slug=None, difficulty="medium"):
    return {
        "slug": slug,
        "url": f"https://example.com/questions/{url_slug or slug}",
        "title": f"SECRET {slug}",
        "format": kind,
        "topics": list(topics),
        "tags": list(tags),
        "difficulty": difficulty,
    }


@pytest.fixture
def source(tmp_path):
    def make(questions, companies):
        (tmp_path / "data").mkdir()
        (tmp_path / "data" / "questions.jsonl").write_text(
            "".join(json.dumps(q) + "\n" for q in questions), encoding="utf-8"
        )
        for name, rows in companies.items():
            d = tmp_path / "companies" / name.lower()
            d.mkdir(parents=True)
            (d / "README.md").write_text(f"# {name} interview questions\n", encoding="utf-8")
            with (d / "all.csv").open("w", encoding="utf-8", newline="") as f:
                w = csv.DictWriter(f, ["Title", "Round", "Last Reported", "Link"])
                w.writeheader()
                for slug, rnd, last in rows:
                    link = f"https://example.com/questions/{slug}"
                    w.writerow(
                        {"Title": "SECRET", "Round": rnd, "Last Reported": last, "Link": link}
                    )
        return tmp_path

    return make


def test_counts_only_what_was_an_oa_at_that_company(source):
    src = source(
        [
            question("a", ["arrays", "hashing"], url_slug="x-a"),  # joined by link, not slug
            question("b", ["graphs"], tags=["BFS"]),
            question("c", kind="object-oriented-programming"),
            question("d"),
        ],
        {
            "Acme": [
                ("x-a", "OA; Phone screen", "2026-11-03"),
                ("b", "Onsite", "2026-12-01"),
                ("c", "OA", "2026-10"),
                ("d", "OA", ""),
            ],
            "Beta": [("b", "OA", "2026-01-01")],
            "Gamma": [("b", "Onsite", "2026-01-01")],
        },
    )
    ix = oa.build(src, dt.date(2026, 12, 28))
    acme, beta = ix["companies"]
    assert acme == {
        "name": "Acme",
        "questions": 3,
        "coding": 2,
        "labelled": 1,
        "design": 1,
        "topics": {"arrays-hashing": 1},  # arrays and hashing are one topic here
        "difficulty": {"medium": 2},
        "formats": {"algorithm": 2, "object-oriented-programming": 1},
        "last_reported": "2026-11",
    }
    assert beta["topics"] == {"graphs": 1}
    assert ix["prior"]["graphs"] == pytest.approx(1.5 / 3)
    assert ix["children"]["bfs"] == {"parent": "graphs", "share": 0.75}
    assert "SECRET" not in oa.dump(ix)
    assert json.loads(oa.dump(ix)) == ix


def test_bad_sources_are_refused(source, tmp_path):
    src = source([question("a", ["quantum"])], {"Acme": [("a", "OA", "")]})
    with pytest.raises(oa.SourceError, match="quantum"):
        oa.build(src, dt.date(2026, 12, 28))


def test_a_mismatched_checkout_is_refused(source):
    src = source([question("a")], {"Acme": [("a", "OA", ""), ("gone", "OA", "")]})
    with pytest.raises(oa.SourceError, match="1 of 2"):
        oa.read(src)


def test_evaluation_prefers_company_mixes_when_companies_differ():
    def row(company, i, topic):
        return oa.Row(company, f"{company}{i}", oa.CODING, None, frozenset({topic}), None)

    rows = [row("A", i, "graphs") for i in range(40)] + [row("B", i, "strings") for i in range(40)]
    losses = oa.log_loss(rows, [5.0], seeds=1)
    mean = {k: sum(v for _, v in x) / len(x) for k, x in losses.items()}
    assert mean["company, K=5"] < mean["all OAs together"] < mean["every topic the same"]
    assert "company, K=5" in oa.report(losses)


def test_committed_index_holds_counts_only():
    ix = json.loads(oa.DEFAULT_FILE.read_text(encoding="utf-8"))
    assert {*ix["prior"], *ix["children"], "design"} == TAGS
    assert ix["license"] == "CC BY 4.0" and ix["source_url"].startswith("https://")
    names = [c["name"] for c in ix["companies"]]
    assert len(names) == len(set(names)) > 200
    for c in ix["companies"]:
        assert set(c) == {
            "name", "questions", "coding", "labelled", "design", "topics", "difficulty",
            "formats", "last_reported",
        }  # fmt: skip
        assert c["labelled"] <= c["coding"] <= c["questions"]
        assert set(c["topics"]) <= set(ix["prior"])
        assert max(c["topics"].values(), default=0) <= c["labelled"]


@pytest.mark.skipif(
    not URL.split("?")[0].endswith("_test"), reason="needs TEST_DATABASE_URL (a *_test database)"
)
def test_load_replaces_the_index():
    """Runs the real migration's tables inside a transaction that is rolled back."""
    sql = (MIGRATIONS / "V13__oa_profiles.sql").read_text(encoding="utf-8")
    ix = json.loads(oa.DEFAULT_FILE.read_text(encoding="utf-8"))
    with psycopg.connect(URL) as conn:
        conn.execute("DROP SCHEMA IF EXISTS practice CASCADE")
        conn.execute("CREATE SCHEMA practice")
        conn.execute("CREATE TABLE practice.tags (slug TEXT)")
        with conn.cursor() as cur:
            cur.executemany("INSERT INTO practice.tags VALUES (%s)", [(t,) for t in TAGS])
        # Up to the user tables, which need core.users.
        conn.execute(sql[: sql.index("CREATE TABLE practice.oa_reports")])
        assert oa.load(conn, ix) == len(ix["companies"])
        ix["companies"] = ix["companies"][:5]
        assert oa.load(conn, ix) == 5
        n = conn.execute("SELECT count(*), max(prior_strength) FROM practice.oa_index").fetchone()
        assert n == (1, oa.PRIOR_STRENGTH)
        assert conn.execute("SELECT count(*) FROM practice.oa_index_companies").fetchone() == (5,)
        ix["prior"]["quantum"] = 0.1
        with pytest.raises(oa.SourceError, match="quantum"):
            oa.load(conn, ix)
        conn.rollback()
