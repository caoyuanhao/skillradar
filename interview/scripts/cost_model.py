"""Expected API cost of a mock interview (P8), turn by turn. Calls nothing.

The behavioral interview uses what six trial interviews measured (2026-12-28 and
2026-12-30: 54 turns, $0.0074 each), the report what three measured (5,000 to
6,100 tokens in, 1,400 to 1,900 out, $0.05 to $0.06). The other token counts are
assumptions until those interviews exist. Prices are the Claude API list prices
of 2026-12 in USD per million tokens.

    python interview/scripts/cost_model.py
"""

from dataclasses import dataclass

# input, output, cache read, cache write (5 min), cache write (1 h)
PRICES = {
    "claude-opus-5-6": (4.0, 20.0, 0.20, 5.0, 8.0),
    "claude-sonnet-5-6": (2.0, 10.0, 0.10, 2.5, 4.0),
}


@dataclass(frozen=True)
class Session:
    name: str
    turns: int
    prefix: int  # rules, company style, question plan, opening
    user: int  # tokens per answer, code snapshots and the controller's note included
    out: int  # tokens per interviewer turn: thinking, decision and what is said
    long_gaps: bool = False  # minutes of typing between turns, so the 1-hour cache


def interview(s: Session, model: str, scale: float = 1.0) -> tuple[float, int]:
    """Cost of all turns, and the final transcript size. Each turn reads the
    cached history and writes what is new (the last reply and the answer)."""
    _, out_price, read, write5, write60 = PRICES[model]
    write = write60 if s.long_gaps else write5
    cached, cost, user, out = 0, 0.0, s.user * scale, s.out * scale
    new = s.prefix
    for _ in range(round(s.turns * scale)):
        new += user
        cost += cached * read + new * write + out * out_price
        cached += new
        new = out
    return cost / 1e6, round(cached + out)


def evaluation(said: int, model: str, out: int = 2000, rubric: int = 2500) -> float:
    """said: the conversation without the interviewer's own instructions."""
    price = PRICES[model]
    return ((said + rubric) * price[0] + out * price[1]) / 1e6


SESSIONS = [
    Session("behavioral", 12, 2100, 250, 160, long_gaps=True),  # measured
    Session("coding", 18, 3500, 600, 450, long_gaps=True),
    Session("resume", 20, 4500, 250, 450),
]

if __name__ == "__main__":
    for model in PRICES:
        print(model)
        for s in SESSIONS:
            for label, scale in (("typical", 1.0), ("long", 1.5)):
                talk, size = interview(s, model, scale)
                score = evaluation(size - s.prefix, "claude-opus-5-6")
                print(
                    f"  {s.name:<11}{label:<8} talk ${talk:.2f}  score ${score:.2f}"
                    f"  total ${talk + score:.2f}  ({size:,} tokens)"
                )
    model = "claude-opus-5-6"
    typical = [(interview(s, model), s.prefix) for s in SESSIONS]
    talk = sum(cost for (cost, _), _ in typical) / len(typical)
    score = sum(evaluation(size - prefix, model) for (_, size), prefix in typical) / len(typical)
    print(f"average: talk ${talk:.3f}, score ${score:.3f}")
    simulated = 24 * (talk * 1.6)  # the simulated candidate adds about 60% of the interviewer
    repeat = (10 * 5 + 14) * score / 2  # 10 transcripts 5 times, 14 once, in batches (half price)
    development = 15 * (talk + score)
    print(f"24 simulated transcripts ${simulated:.2f}, calibration scoring ${repeat:.2f}")
    print(f"three rounds of scoring ${3 * repeat:.2f}; 15 development sessions ${development:.2f}")
