"""The interviewer model behind a small interface, and what a call costs."""

from __future__ import annotations

import logging
import time
from dataclasses import dataclass
from typing import Any, Protocol

import anthropic
from pydantic import BaseModel

log = logging.getLogger(__name__)

# Thinking counts toward this too. A turn needs a few hundred tokens; the limit
# is what one call can cost at most (about $0.10 with the output price below).
MAX_TOKENS = 4000
# Typed answers often take longer than five minutes, so the cached conversation
# is kept for an hour.
CACHE = {"type": "ephemeral", "ttl": "1h"}
FALLBACK_BETA = "server-side-fallback-2026-07-01"

# USD per million tokens: input, output, cache read, cache write (5 min, 1 h).
# Claude API list prices, 2026-12. The interviewer's model must be listed here,
# or the spending limits could not work; the others can stand in for it.
PRICES = {
    "claude-opus-5-6": (4.0, 20.0, 0.20, 5.0, 8.0),
    "claude-sonnet-5-6": (2.0, 10.0, 0.10, 2.5, 4.0),
    "claude-opus-5-5": (4.0, 20.0, 0.20, 5.0, 8.0),
    "claude-sonnet-5-5": (2.0, 10.0, 0.10, 2.5, 4.0),
    "claude-opus-5": (5.0, 25.0, 0.50, 6.25, 10.0),
    "claude-opus-4-8": (5.0, 25.0, 0.50, 6.25, 10.0),
}
DEAREST = max(PRICES.values())


@dataclass(frozen=True)
class Profile:
    """How one kind of call is made."""

    effort: str | None = None  # None: the client's
    max_tokens: int = MAX_TOKENS
    timeout: float = 40.0  # seconds, per attempt
    cached: bool = True  # worth it only for a conversation that goes on


TURN = Profile()


class Usage(BaseModel):
    """Tokens and cost of one request, all attempts of a fallback included."""

    model: str
    input_tokens: int = 0
    cache_read_tokens: int = 0
    cache_write_tokens: int = 0
    output_tokens: int = 0
    cost_usd: float = 0.0
    latency_ms: int = 0


class Reply(BaseModel):
    # The content blocks exactly as returned: they go back unchanged in later requests.
    content: list[dict[str, Any]]
    text: str
    stop_reason: str | None
    usage: Usage


class ModelUnavailable(Exception):
    """No answer this time (network, rate limit, overload); trying again can help."""


class ModelRejected(Exception):
    """The API refused the request itself; the same request will fail again."""


class Model(Protocol):
    async def reply(
        self,
        system: list[str],
        messages: list[dict[str, Any]],
        schema: dict[str, object],
        profile: Profile = TURN,
    ) -> Reply: ...


def usage_of(message: Any, latency_ms: int) -> Usage:
    """Totals over the attempts of a request. After a safety refusal another
    model may have answered; each attempt is billed at its own model's price."""
    top = message.usage
    # Absent or empty: a single attempt, described by the top-level numbers.
    attempts = getattr(top, "iterations", None) or [top]
    out = Usage(model=message.model, latency_ms=latency_ms)
    for a in attempts:
        model = getattr(a, "model", None) or message.model
        price = PRICES.get(model)
        if price is None:
            log.warning("no price for model %s: counting the highest one", model)
            price = DEAREST
        fresh, written, read = (
            a.input_tokens,
            a.cache_creation_input_tokens or 0,
            a.cache_read_input_tokens or 0,
        )
        split = getattr(a, "cache_creation", None)
        short = split.ephemeral_5m_input_tokens if split else 0
        out.input_tokens += fresh
        out.cache_read_tokens += read
        out.cache_write_tokens += written
        out.output_tokens += a.output_tokens
        out.cost_usd += (
            fresh * price[0]
            + a.output_tokens * price[1]
            + read * price[2]
            + short * price[3]
            + (written - short) * price[4]
        ) / 1e6
    out.cost_usd = round(out.cost_usd, 6)
    return out


class Claude:
    """Claude through the Messages API. If a safety check declines a request,
    the API lets another model answer it (server-side fallback)."""

    def __init__(self, api_key: str, model: str, effort: str, http_client: Any = None) -> None:
        if model not in PRICES:
            raise ValueError(f"no price known for {model}, so spending could not be limited")
        self.model = model
        self.effort = effort
        self._client = anthropic.AsyncAnthropic(
            api_key=api_key,
            max_retries=2,
            http_client=http_client,
        )

    async def reply(
        self,
        system: list[str],
        messages: list[dict[str, Any]],
        schema: dict[str, object],
        profile: Profile = TURN,
    ) -> Reply:
        blocks: list[dict[str, Any]] = [{"type": "text", "text": text} for text in system]
        if profile.cached:
            # The first block is the same in every interview: its own cache entry.
            blocks[0]["cache_control"] = CACHE
        started = time.monotonic()
        try:
            message = await self._client.beta.messages.create(
                model=self.model,
                max_tokens=profile.max_tokens,
                system=blocks,
                messages=messages,
                output_config={
                    "effort": profile.effort or self.effort,
                    "format": {"type": "json_schema", "schema": schema},
                },
                cache_control=CACHE if profile.cached else anthropic.omit,
                betas=[FALLBACK_BETA],
                fallbacks="default",
                timeout=anthropic.Timeout(profile.timeout, connect=5.0),
            )
        except (
            anthropic.BadRequestError,
            anthropic.AuthenticationError,
            anthropic.PermissionDeniedError,
            anthropic.NotFoundError,
            anthropic.PaymentRequiredError,
        ) as e:
            # The message could quote the conversation, so only the kind is logged.
            log.error("model request rejected: %s, request %s", type(e).__name__, e.request_id)
            raise ModelRejected(type(e).__name__) from e
        except anthropic.APIStatusError as e:
            log.warning("model unavailable: HTTP %s, request %s", e.status_code, e.request_id)
            raise ModelUnavailable(f"HTTP {e.status_code}") from e
        except anthropic.APIError as e:  # connection errors, timeouts, unreadable responses
            log.warning("model unavailable: %s", type(e).__name__)
            raise ModelUnavailable(type(e).__name__) from e
        texts = [b.text for b in message.content if b.type == "text"]
        return Reply(
            content=[b.to_dict(mode="json") for b in message.content],
            text=texts[-1] if texts else "",
            stop_reason=message.stop_reason,
            usage=usage_of(message, round((time.monotonic() - started) * 1000)),
        )
