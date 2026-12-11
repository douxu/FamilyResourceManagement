import json

import httpx
import pytest

from family_assistant.api_client import FRMClient
from family_assistant.tools import build_tools


def client_with(handler) -> FRMClient:
    return FRMClient(
        "http://frm.test",
        transport=httpx.MockTransport(handler),
    )


@pytest.mark.asyncio
async def test_tools_map_search_parameters() -> None:
    seen = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["path"] = request.url.path
        seen["params"] = dict(request.url.params)
        return httpx.Response(200, json={
            "data": {"items": [{"id": "item-1", "name": "电池"}], "total": 1}
        })

    tools = {tool.name: tool for tool in build_tools(client_with(handler), "token-a")}
    result = await tools["search_items"].ainvoke({
        "name": "电池",
        "category": "日用品",
        "location": "储藏室",
        "page": 2,
        "page_size": 10,
    })
    payload = json.loads(result)

    assert payload["total"] == 1
    assert seen["path"] == "/api/v1/items"
    assert seen["params"]["name"] == "电池"
    assert seen["params"]["category"] == "日用品"
    assert seen["params"]["location"] == "储藏室"
    assert seen["params"]["page"] == "2"


@pytest.mark.asyncio
async def test_tools_map_expiring_parameters() -> None:
    seen = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["params"] = dict(request.url.params)
        return httpx.Response(200, json={"data": {"items": [], "total": 0}})

    tools = {tool.name: tool for tool in build_tools(client_with(handler), "token-a")}
    await tools["list_expiring_items"].ainvoke({"within_days": 7, "category": "食品"})
    assert seen["params"]["within_days"] == "7"
    assert seen["params"]["category"] == "食品"


@pytest.mark.asyncio
async def test_tool_error_is_returned_as_payload() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(500, json={"error": {"message": "down"}})

    tools = {tool.name: tool for tool in build_tools(client_with(handler), "token-a")}
    payload = json.loads(await tools["search_items"].ainvoke({"name": "电池"}))
    assert payload["items"] == []
    assert "error" in payload
