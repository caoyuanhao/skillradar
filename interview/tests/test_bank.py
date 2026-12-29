import random

import pytest

from interview import bank


def test_the_bank_is_well_formed():
    questions = [q for t in bank.themes() for q in t.questions]
    assert len({q.id for q in questions}) == len(questions)
    assert len({q.text for q in questions}) == len(questions)
    for theme in bank.themes():
        assert len(theme.questions) >= 3
        assert all(q.id.startswith(f"{theme.id}-") for q in theme.questions)
    for q in questions:
        assert q.text[-1] in ".?" and q.look_for[-1] not in ".?"


@pytest.mark.parametrize("minutes", bank.QUESTIONS)
def test_every_question_has_its_own_theme(minutes):
    for seed in range(50):
        picked = bank.pick(minutes, [], [], random.Random(seed))
        assert len(picked) == bank.QUESTIONS[minutes]
        assert len({q.theme for q in picked}) == len(picked)


def test_chosen_themes_share_the_questions():
    picked = bank.pick(45, ["conflict", "failure"], [], random.Random(1))
    assert sorted(q.id.split("-")[0] for q in picked) == ["conflict"] * 2 + ["failure"] * 2
    assert len({q.id for q in picked}) == 4
    # A theme has three questions; a longer interview doesn't repeat them.
    assert len(bank.pick(45, ["failure"], [], random.Random(1))) == 3


def test_recent_questions_come_back_only_when_a_theme_has_no_others():
    theme = next(t for t in bank.themes() if t.id == "conflict")
    ids = [q.id for q in theme.questions]
    for seed in range(20):
        picked = bank.pick(15, ["conflict"], ids[:1], random.Random(seed))
        assert {q.id for q in picked} == set(ids[1:])
        assert len(bank.pick(15, ["conflict"], ids, random.Random(seed))) == 2


@pytest.mark.parametrize(("minutes", "wanted"), [(20, []), (30, ["astrology"])])
def test_unknown_settings_are_refused(minutes, wanted):
    with pytest.raises(ValueError):
        bank.pick(minutes, wanted, [], random.Random(0))
