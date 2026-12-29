import random

import pytest

from interview import flow, interviewer
from interview.flow import Action as A
from interview.flow import State

PLAN, _ = interviewer.start(30, None, [], [], random.Random(1))  # 3 questions, last 3 min to close
RICH = 1.0


@pytest.mark.parametrize(
    ("state", "seconds", "budget", "expected"),
    [
        (State(), 1700, RICH, [A.FOLLOW_UP, A.HINT, A.NEXT_QUESTION]),
        (State(follow_ups=3), 1500, RICH, [A.HINT, A.NEXT_QUESTION]),
        (State(follow_ups=3, hints=2), 1500, RICH, [A.NEXT_QUESTION]),
        # the last question, or no time for another one
        (State(question=2), 900, RICH, [A.FOLLOW_UP, A.HINT, A.WRAP_UP]),
        (State(), 359, RICH, [A.FOLLOW_UP, A.HINT, A.WRAP_UP]),
        (State(), 360, RICH, [A.FOLLOW_UP, A.HINT, A.NEXT_QUESTION]),
        # the last tenth belongs to the candidate's questions
        (State(), 180, RICH, [A.WRAP_UP]),
        (State(), 1700, 0.19, [A.WRAP_UP]),
        (State(), 0, RICH, [A.END]),
        (State(phase="candidate_questions"), 100, RICH, [A.ANSWER, A.END]),
        (State(phase="candidate_questions", candidate_questions=3), 100, RICH, [A.END]),
        (State(phase="candidate_questions"), 100, 0.19, [A.END]),
        (State(phase="candidate_questions"), -5, RICH, [A.END]),
    ],
)
def test_allowed(state, seconds, budget, expected):
    assert flow.allowed(PLAN, state, seconds, budget) == expected


def test_nothing_happens_after_the_end():
    with pytest.raises(ValueError):
        flow.allowed(PLAN, State(phase="ended"), 100, RICH)


def test_a_new_question_starts_its_own_count():
    s = State()
    for a in (A.FOLLOW_UP, A.HINT, A.FOLLOW_UP):
        s = flow.advance(s, a)
    assert s == State(follow_ups=2, hints=1)
    assert flow.advance(s, A.NEXT_QUESTION) == State(question=1)


def test_the_default_moves_on():
    for state in (State(), State(question=2), State(phase="candidate_questions")):
        action = flow.default(flow.allowed(PLAN, state, 900, RICH))
        assert action in (A.NEXT_QUESTION, A.WRAP_UP, A.END)


def test_every_interview_ends():
    rng = random.Random(7)
    longest = 0
    for _ in range(300):
        state, turns, seconds = State(), 0, 1800.0
        while state.phase != "ended":
            state = flow.advance(state, rng.choice(flow.allowed(PLAN, state, seconds, RICH)))
            assert state.question < len(PLAN.questions)
            turns += 1
            seconds -= rng.uniform(0, 120)
        longest = max(longest, turns)
    # 3 questions x (3 follow-ups + 2 hints + moving on) + 3 answers + the end
    assert longest <= 22
