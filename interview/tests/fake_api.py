"""A stand-in for the Claude Messages API: free, scripted, and strict about the
rules the real one enforces on conversations. Used by the tests, and as a
server to try the whole stack without spending anything: see
deploy/compose/fake-claude.yml, or, for a service started by hand,

    uv run python tests/fake_api.py 9123
    ANTHROPIC_BASE_URL=http://127.0.0.1:9123 ANTHROPIC_API_KEY=fake ...

Every reply carries a thinking block whose signature covers everything before
it; a later request in which any of that changed gets a 400, like the real API.
By default it follows up once per question, answers one question of the
candidate's, then ends. A request for a report gets one that quotes the answers.
A candidate message can ask for trouble: [[refuse]], [[schema]], [[overloaded]],
[[reject]], [[slow]].
"""

from __future__ import annotations

import hashlib
import json
import re
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

FORBIDDEN = ("temperature", "top_p", "top_k", "tool_choice", "thinking")


class Rejected(Exception):
    pass


def _plain(value: Any) -> Any:
    """Without cache markers, which may move; strings as text blocks."""
    if isinstance(value, list):
        return [_plain(v) for v in value]
    if isinstance(value, dict):
        out = {k: _plain(v) for k, v in value.items() if k != "cache_control"}
        if "role" in out and isinstance(out["content"], str):
            out["content"] = [{"type": "text", "text": out["content"]}]
        return out
    return value


def _digest(system: Any, messages: list[Any]) -> str:
    text = json.dumps([_plain(system), _plain(messages)], sort_keys=True, ensure_ascii=False)
    return hashlib.sha256(text.encode()).hexdigest()


def _tokens(value: Any) -> int:
    return len(json.dumps(_plain(value), ensure_ascii=False)) // 4


def text_of(message: dict[str, Any]) -> str:
    c = message["content"]
    return c if isinstance(c, str) else "".join(b.get("text", "") for b in c)


class FakeApi:
    def __init__(self, script: list[Any] | None = None) -> None:
        # What to answer, first to last: a decision (dict), raw text (str), a stop
        # reason other than end_turn (("stop", reason)) or an error (HTTP status).
        # Past the end: the default behavior described above.
        self.script = list(script or [])
        self.requests: list[dict[str, Any]] = []
        self.headers: list[dict[str, str]] = []
        self.cached: dict[str, int] = {}

    def handle(self, headers: dict[str, str], body: dict[str, Any]) -> tuple[int, dict[str, Any]]:
        self.headers.append(headers)
        self.requests.append(body)
        try:
            self.check(headers, body)
        except Rejected as e:
            return 400, _error("invalid_request_error", str(e))
        step = self.script.pop(0) if self.script else self.default(body)
        if isinstance(step, int):
            return step, _error("overloaded_error" if step == 529 else "error", "scripted")
        if isinstance(step, tuple):
            return 200, self.message(body, "", step[1])
        text = step if isinstance(step, str) else json.dumps(step)
        return 200, self.message(body, text, "end_turn")

    def check(self, headers: dict[str, str], body: dict[str, Any]) -> None:
        if not headers.get("authorization", "").startswith("Bearer "):
            raise Rejected("no key")
        for name in FORBIDDEN:
            if name in body:
                raise Rejected(f"{name} is not supported")
        beta = headers.get("anthropic-beta", "")
        if body.get("fallbacks") and "server-side-fallback-2026-07-01" not in beta:
            raise Rejected("fallbacks needs its beta header")
        messages = body["messages"]
        for i, m in enumerate(messages):
            before = messages[i - 1]["role"] if i else None
            after = messages[i + 1]["role"] if i + 1 < len(messages) else None
            if m["role"] == "system" and (before != "user" or after not in (None, "assistant")):
                raise Rejected(f"messages.{i}: misplaced system message")
            if m["role"] == "assistant" and (i == 0 or after is None):
                raise Rejected(f"messages.{i}: conversations start and end with the user")
            for b in m["content"] if isinstance(m["content"], list) else []:
                if b["type"] == "thinking" and b["signature"] != _digest(
                    body["system"], messages[:i]
                ):
                    raise Rejected(f"messages.{i}: Invalid signature in thinking block")

    def default(self, body: dict[str, Any]) -> Any:
        wanted = body["output_config"]["format"]["schema"]["properties"]
        if "dimensions" in wanted:
            return self.report(body, wanted["dimensions"]["properties"])
        said = [text_of(m) for m in body["messages"] if m["role"] == "user"][-1]
        for word, step in (
            ("[[refuse]]", ("stop", "refusal")),
            ("[[schema]]", ("stop", "schema_enforcement_failed")),
            ("[[overloaded]]", 529),
            ("[[reject]]", 400),
        ):
            if word in said:
                return step
        if "[[slow]]" in said:
            time.sleep(5)
        note = text_of(body["messages"][-1])
        allowed = re.search(r"Allowed now: ([a-z_, ]+)\.", note)[1].split(", ")
        plan = re.findall(r"^\d+\. \(.*?\) (.*)$", body["system"][1]["text"], re.M)
        if "follow_up" in allowed and " 0 of 3 follow-ups" in note:
            action, say = "follow_up", "What was your own part in that?"
        elif "next_question" in allowed:
            n = int(re.search(r"ask question (\d+)", note)[1])
            action, say = "next_question", f"Thanks, that's clear. {plan[n - 1]}"
        elif "wrap_up" in allowed:
            action = "wrap_up"
            say = "Those were all my questions. What would you like to know?"
        elif "answer" in allowed and "far: 0 of" in note:
            action = "answer"
            say = "That differs from company to company. Is there anything else?"
        else:
            action, say = "end", "Thank you for your time. Goodbye."
        return {"action": action, "reason": f"SECRET reason for {action}", "say": say}

    def report(self, body: dict[str, Any], dimensions: Any) -> dict[str, Any]:
        asked = text_of(body["messages"][0])
        talk = json.loads(asked[asked.index("The interview:") + len("The interview:") :])
        scores = [2, 3, 4, 1, None, 3]
        return {
            "dimensions": {
                name: {
                    "evidence": [talk[i % len(talk)]["candidate"][:120]] if score else [],
                    "comment": f"Scripted comment on {name}.",
                    "score": score,
                    "suggestion": f"Scripted suggestion for {name}.",
                }
                for i, (name, score) in enumerate(zip(dimensions, scores, strict=True))
            },
            "questions": [
                {"question": n, "feedback": f"Scripted feedback on question {n}."}
                for n in sorted({e["question"] for e in talk})
            ],
            "summary": "Scripted summary of the interview.",
        }

    def message(self, body: dict[str, Any], text: str, stop: str) -> dict[str, Any]:
        system, messages = body["system"], body["messages"]
        # Longest part of the conversation that an earlier request left in the cache.
        read = max(
            (self.cached.get(_digest(system, messages[:n]), 0) for n in range(len(messages) + 1)),
            default=0,
        )
        total = _tokens(system) + sum(_tokens(m) for m in messages)
        self.cached[_digest(system, messages)] = total
        content = [
            {"type": "thinking", "thinking": "", "signature": _digest(system, messages)},
            {"type": "text", "text": text},
        ]
        written = total - read
        return {
            "id": f"msg_{len(self.requests)}",
            "type": "message",
            "role": "assistant",
            "model": body["model"],
            "content": content if stop == "end_turn" else [],
            "stop_reason": stop,
            "stop_sequence": None,
            "usage": {
                "input_tokens": 0,
                "cache_read_input_tokens": read,
                "cache_creation_input_tokens": written,
                "cache_creation": {
                    "ephemeral_5m_input_tokens": 0,
                    "ephemeral_1h_input_tokens": written,
                },
                "output_tokens": 300,
            },
        }


def _error(kind: str, message: str) -> dict[str, Any]:
    return {"type": "error", "error": {"type": kind, "message": message}, "request_id": "req_fake"}


class Handler(BaseHTTPRequestHandler):
    api = FakeApi()

    def do_POST(self) -> None:
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        headers = {k.lower(): v for k, v in self.headers.items()}
        status, answer = self.api.handle(headers, body)
        data = json.dumps(answer).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


if __name__ == "__main__":
    # Only this machine, unless told otherwise: fake_api.py <port> [<address>]
    address = sys.argv[2] if len(sys.argv) > 2 else "127.0.0.1"
    ThreadingHTTPServer((address, int(sys.argv[1])), Handler).serve_forever()
