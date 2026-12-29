import pytest
from anthropic.types.beta import BetaMessage

from interview.claude import Claude, usage_of


def message(model="claude-opus-5-6", **usage):
    return BetaMessage.model_validate(
        {
            "id": "msg_1",
            "type": "message",
            "role": "assistant",
            "model": model,
            "content": [],
            "stop_reason": "end_turn",
            "stop_sequence": None,
            "usage": {"input_tokens": 0, "output_tokens": 0, **usage},
        }
    )


def test_cost_of_a_plain_call():
    u = usage_of(
        message(
            input_tokens=1000,
            output_tokens=500,
            cache_read_input_tokens=10_000,
            cache_creation_input_tokens=3000,
            cache_creation={"ephemeral_5m_input_tokens": 1000, "ephemeral_1h_input_tokens": 2000},
        ),
        1234,
    )
    # 1000 x $4 + 500 x $20 + 10000 x $0.20 + 1000 x $5 + 2000 x $8, per million
    assert u.cost_usd == pytest.approx((4000 + 10_000 + 2000 + 5000 + 16_000) / 1e6)
    assert (u.input_tokens, u.cache_read_tokens, u.cache_write_tokens) == (1000, 10_000, 3000)
    assert (u.output_tokens, u.latency_ms) == (500, 1234)


def test_cost_when_another_model_had_to_answer():
    attempt = {"cache_creation_input_tokens": 0, "cache_read_input_tokens": 0}
    u = usage_of(
        message(
            model="claude-opus-4-8",
            input_tokens=1000,
            output_tokens=100,
            iterations=[
                {
                    "type": "message",
                    "model": "claude-opus-5-6",
                    "input_tokens": 1000,
                    "output_tokens": 0,
                    **attempt,
                },
                {
                    "type": "fallback_message",
                    "model": "claude-opus-4-8",
                    "input_tokens": 1000,
                    "output_tokens": 100,
                    **attempt,
                },
            ],
        ),
        1,
    )
    assert u.model == "claude-opus-4-8"
    assert u.cost_usd == pytest.approx((1000 * 4 + 1000 * 5 + 100 * 25) / 1e6)
    assert u.input_tokens == 2000


def test_an_unlisted_stand_in_counts_at_the_highest_price():
    u = usage_of(message(model="claude-next", input_tokens=1000, output_tokens=100), 1)
    assert u.cost_usd == pytest.approx((1000 * 5 + 100 * 25) / 1e6)


def test_an_interviewer_without_a_price_is_refused():
    with pytest.raises(ValueError, match="spending"):
        Claude("key", "claude-next", "low")
