from pathlib import Path
from types import SimpleNamespace

from analytics.skill_discovery.prompt import SCHEMA, SkillList, cost_usd
from analytics.skill_discovery.run import parse_message
from analytics.skill_discovery.taxonomy import Taxonomy, normalize

REPO = Path(__file__).resolve().parents[2]


def test_normalize():
    assert normalize("Node.js") == "node.js"
    assert normalize(" CI / CD ") == "ci/cd".replace("/", "")
    assert normalize("C++") == "c++"
    assert normalize("C#.") == "c#"


def test_taxonomy_match():
    tax = Taxonomy.load(REPO / "data" / "skills" / "taxonomy.yaml")
    assert tax.match("Kubernetes") == "kubernetes"
    assert tax.match("k8s") == "kubernetes"
    assert tax.match("PostgreSQL") == "postgresql"
    assert tax.match("Postgres") == "postgresql"
    assert tax.match("React.js") == "react"
    assert tax.match("Python programming language") == "python"
    assert tax.match("AWS (Amazon Web Services)") == "aws"
    assert tax.match("Microservices") == "microservices"
    assert tax.match("LLMs") == "llm"
    assert tax.match("Gurobi") is None


def test_schema_matches_model():
    assert set(SCHEMA["properties"]) == set(SkillList.model_fields)
    ok = SkillList.model_validate_json('{"skills": [{"name": "Go", "requirement": "required"}]}')
    assert ok.skills[0].name == "Go"


def test_cost():
    assert cost_usd("claude-opus-5-5", 1_000_000, 0, batch=False) == 4.0
    assert cost_usd("claude-opus-5-5", 0, 1_000_000, batch=True) == 10.0


def _msg(stop_reason, text):
    return SimpleNamespace(
        stop_reason=stop_reason, content=[SimpleNamespace(type="text", text=text)]
    )


def test_parse_message_guards():
    good = _msg("end_turn", '{"skills": [{"name": "Rust", "requirement": "preferred"}]}')
    assert parse_message(good).skills[0].name == "Rust"
    assert parse_message(_msg("refusal", "{}")) is None
    assert parse_message(_msg("max_tokens", '{"skills": [')) is None
    assert (
        parse_message(_msg("end_turn", '{"skills": [{"name": "x", "requirement": "maybe"}]}'))
        is None
    )
