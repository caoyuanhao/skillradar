import json
from collections.abc import Callable
from typing import Any

import httpx2
import pytest
from fake_api import FakeApi

from interview.claude import Claude


def claude(api: FakeApi) -> Claude:
    """The real client, talking to the fake API."""

    def send(request: httpx2.Request) -> httpx2.Response:
        status, answer = api.handle(dict(request.headers), json.loads(request.content))
        return httpx2.Response(status, json=answer)

    http = httpx2.AsyncClient(transport=httpx2.MockTransport(send))
    model = Claude("test-key", "claude-opus-5-6", "low", http_client=http)
    model._client = model._client.with_options(max_retries=0)
    return model


@pytest.fixture
def connect() -> Callable[[FakeApi], Any]:
    return claude
