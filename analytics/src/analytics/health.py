"""Liveness / readiness checks, mirroring the Go services' /healthz and /readyz.

P0 readiness only verifies dependencies are reachable over TCP; real client
pings (asyncpg, redis, aiokafka) replace these once those clients exist.
"""

from __future__ import annotations

import asyncio
import contextlib
from dataclasses import dataclass
from urllib.parse import urlsplit


@dataclass(frozen=True)
class TcpCheck:
    name: str
    host: str
    port: int

    async def run(self, timeout: float = 2.0) -> str | None:
        """Return None when reachable, otherwise an error message."""
        try:
            _, writer = await asyncio.wait_for(
                asyncio.open_connection(self.host, self.port), timeout=timeout
            )
        except (OSError, TimeoutError) as exc:
            return f"{type(exc).__name__}: {exc}" if str(exc) else type(exc).__name__
        writer.close()
        with contextlib.suppress(OSError):
            await writer.wait_closed()
        return None


def _from_url(name: str, raw: str, default_port: int) -> TcpCheck:
    parts = urlsplit(raw)
    if not parts.hostname:
        raise ValueError(f"{name}: cannot parse host from {raw!r}")
    return TcpCheck(name, parts.hostname, parts.port or default_port)


def build_checks(database_url: str, redis_url: str, kafka_brokers: str) -> list[TcpCheck]:
    checks: list[TcpCheck] = []
    if database_url:
        checks.append(_from_url("postgres", database_url, 5432))
    if redis_url:
        checks.append(_from_url("redis", redis_url, 6379))
    if kafka_brokers:
        first = kafka_brokers.split(",")[0].strip()
        host, _, port = first.rpartition(":")
        checks.append(TcpCheck("kafka", host or first, int(port) if host else 9092))
    return checks


async def run_checks(checks: list[TcpCheck]) -> dict[str, dict[str, str]]:
    errors = await asyncio.gather(*(c.run() for c in checks))
    return {
        c.name: ({"status": "UP"} if err is None else {"status": "DOWN", "error": err})
        for c, err in zip(checks, errors, strict=True)
    }
