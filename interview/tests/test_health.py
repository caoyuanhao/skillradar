import asyncio
import socket

import pytest
from fastapi.testclient import TestClient

from interview.health import TcpCheck, build_checks
from interview.main import Settings, create_app


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def test_healthz():
    client = TestClient(create_app(Settings(app_version="test")))
    resp = client.get("/healthz")
    assert resp.status_code == 200
    assert resp.json() == {"service": "interview", "version": "test", "status": "UP"}


def test_readyz_without_dependencies_is_up():
    resp = TestClient(create_app(Settings())).get("/readyz")
    assert resp.status_code == 200
    assert resp.json()["checks"] == {}


def test_readyz_reports_unreachable_dependency():
    port = _free_port()  # nothing listens here
    app = create_app(Settings(redis_url=f"redis://127.0.0.1:{port}/0"))
    resp = TestClient(app).get("/readyz")
    assert resp.status_code == 503
    body = resp.json()
    assert body["status"] == "DOWN"
    assert body["checks"]["redis"]["status"] == "DOWN"


def test_tcp_check_reachable():
    async def scenario() -> str | None:
        server = await asyncio.start_server(lambda r, w: w.close(), "127.0.0.1", 0)
        port = server.sockets[0].getsockname()[1]
        async with server:
            return await TcpCheck("x", "127.0.0.1", port).run()

    assert asyncio.run(scenario()) is None


@pytest.mark.parametrize(
    ("db", "redis", "kafka", "expected"),
    [
        (
            "postgres://u:p@db:5432/x?sslmode=disable",
            "redis://cache/0",
            "k1:9092, k2:9092",
            {"postgres": ("db", 5432), "redis": ("cache", 6379), "kafka": ("k1", 9092)},
        ),
        ("", "", "", {}),
    ],
)
def test_build_checks(db, redis, kafka, expected):
    got = {c.name: (c.host, c.port) for c in build_checks(db, redis, kafka)}
    assert got == expected
