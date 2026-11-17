"""FastAPI entrypoint for the analytics service.

Health and readiness, plus the trend API (/v1/trends). Later phases add
resume parsing, problem generation, the agent and the MCP server
(docs/DESIGN.md §4 ②③④⑤⑥).
"""

from __future__ import annotations

import logging
from contextlib import asynccontextmanager
from functools import lru_cache

from fastapi import FastAPI, Response, status
from psycopg_pool import AsyncConnectionPool
from pydantic_settings import BaseSettings, SettingsConfigDict

from .health import build_checks, run_checks
from .trends.api import router as trends_router
from .trends.repo import PgTrendRepo

SERVICE = "analytics"


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    app_version: str = "dev"
    log_level: str = "info"
    database_url: str = ""
    redis_url: str = ""
    kafka_brokers: str = ""


@lru_cache
def get_settings() -> Settings:
    return Settings()


def create_app(settings: Settings | None = None) -> FastAPI:
    settings = settings or get_settings()
    logging.basicConfig(level=settings.log_level.upper())
    checks = build_checks(settings.database_url, settings.redis_url, settings.kafka_brokers)

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        pool = None
        if settings.database_url and not hasattr(app.state, "trend_repo"):
            dsn = settings.database_url.replace("postgres://", "postgresql://", 1)
            pool = AsyncConnectionPool(dsn, min_size=1, max_size=8, open=False)
            await pool.open()
            app.state.trend_repo = PgTrendRepo(pool)
        yield
        if pool is not None:
            await pool.close()

    app = FastAPI(title=f"SkillRadar {SERVICE}", version=settings.app_version, lifespan=lifespan)
    app.include_router(trends_router)

    @app.get("/healthz")
    async def healthz() -> dict[str, str]:
        return {"service": SERVICE, "version": settings.app_version, "status": "UP"}

    @app.get("/readyz")
    async def readyz(response: Response) -> dict[str, object]:
        results = await run_checks(checks)
        ok = all(r["status"] == "UP" for r in results.values())
        if not ok:
            response.status_code = status.HTTP_503_SERVICE_UNAVAILABLE
        return {
            "service": SERVICE,
            "version": settings.app_version,
            "status": "UP" if ok else "DOWN",
            "checks": results,
        }

    return app


app = create_app()
