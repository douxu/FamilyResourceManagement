import httpx
import pytest

from family_assistant.api_client import AuthError, FRMClient, QueryError


def make_client(handler, timeout: float = 2.0) -> FRMClient:
    return FRMClient(
        "http://frm.test",
        timeout_seconds=timeout,
        transport=httpx.MockTransport(handler),
    )


@pytest.mark.asyncio
async def test_search_items_sends_auth_and_params() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.headers["authorization"] == "Bearer token-a"
        assert request.url.path == "/api/v1/items"
        assert request.url.params["name"] == "电池"
        assert request.url.params["page"] == "2"
        assert "category" not in request.url.params
        return httpx.Response(200, json={
            "data": {
                "items": [{"id": "item-1", "name": "电池"}],
                "page": 2,
                "page_size": 10,
                "total": 1,
            }
        })

    result = await make_client(handler).search_items(
        token="token-a", name="电池", page=2, page_size=10
    )
    assert result.total == 1
    assert result.items[0]["id"] == "item-1"
    assert result.page == 2


@pytest.mark.asyncio
async def test_list_expiring_items_sends_window_and_category() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/api/v1/items/expiring"
        assert request.url.params["within_days"] == "7"
        assert request.url.params["category"] == "食品"
        return httpx.Response(200, json={
            "data": {"items": [], "page": 1, "page_size": 20, "total": 0}
        })

    result = await make_client(handler).list_expiring_items(
        token="token-a", within_days=7, category="食品"
    )
    assert result.total == 0
    assert result.items == []


@pytest.mark.asyncio
async def test_unauthorized_maps_to_auth_error() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"error": {"code": "UNAUTHORIZED"}})

    with pytest.raises(AuthError):
        await make_client(handler).search_items(token="bad")


@pytest.mark.asyncio
async def test_server_error_maps_to_query_error() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(500, json={"error": {"code": "INTERNAL_ERROR"}})

    with pytest.raises(QueryError):
        await make_client(handler).search_items(token="token-a")


@pytest.mark.asyncio
async def test_timeout_maps_to_query_error() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        raise httpx.ReadTimeout("timed out", request=request)

    with pytest.raises(QueryError):
        await make_client(handler).search_items(token="token-a")
