import hashlib

import httpx
import pytest
from langchain_core.language_models.fake_chat_models import FakeMessagesListChatModel
from langchain_core.messages import AIMessage

from family_assistant.agent import FamilyAssistant
from family_assistant.api_client import FRMClient
from family_assistant.config import Settings
from family_assistant.sessions import SessionStore


class ToolCallingFakeModel(FakeMessagesListChatModel):
    def bind_tools(self, tools, **kwargs):  # noqa: ANN001, ANN003
        return self


def settings(tmp_path) -> Settings:
    return Settings(
        deepseek_api_key="test-key",
        frm_base_url="http://frm.test",
        assistant_db_path=str(tmp_path / "assistant.db"),
        session_ttl_minutes=60,
    )


def tool_call(name: str = "search_items", args: dict | None = None) -> AIMessage:
    return AIMessage(
        content="",
        tool_calls=[{
            "name": name,
            "args": args or {"name": "电池"},
            "id": "call-1",
            "type": "tool_call",
        }],
    )


@pytest.mark.asyncio
async def test_agent_uses_tool_and_returns_real_result(tmp_path) -> None:
    requests = []

    def handler(request: httpx.Request) -> httpx.Response:
        requests.append(request)
        return httpx.Response(200, json={
            "data": {
                "items": [{
                    "id": "item-1",
                    "name": "备用电池",
                    "location": "储藏室",
                    "quantity": {"amount": 8, "unit": "节"},
                }],
                "total": 1,
            }
        })

    model = ToolCallingFakeModel(responses=[
        tool_call(),
        AIMessage(content="备用电池在储藏室，还有 8 节。"),
    ])
    store = SessionStore(str(tmp_path / "assistant.db"))
    assistant = FamilyAssistant(
        settings(tmp_path),
        store,
        client=FRMClient("http://frm.test", transport=httpx.MockTransport(handler)),
        model=model,
    )

    answer, session_id = await assistant.respond("备用电池在哪里？", token="token-a")

    assert "储藏室" in answer
    assert session_id
    assert requests[0].headers["authorization"] == "Bearer token-a"
    assert requests[0].url.params["name"] == "电池"
    history = await store.messages(session_id, hashlib.sha256(b"token-a").hexdigest())
    assert [m["role"] for m in history] == ["human", "assistant"]


@pytest.mark.asyncio
async def test_agent_reports_empty_result_without_inventing(tmp_path) -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={"data": {"items": [], "total": 0}})

    model = ToolCallingFakeModel(responses=[
        tool_call(),
        AIMessage(content="没有找到符合条件的物品。"),
    ])
    assistant = FamilyAssistant(
        settings(tmp_path),
        SessionStore(str(tmp_path / "assistant.db")),
        client=FRMClient("http://frm.test", transport=httpx.MockTransport(handler)),
        model=model,
    )

    answer, _ = await assistant.respond("备用电池在哪里？", token="token-a")
    assert "没有找到" in answer
    assert "储藏室" not in answer


@pytest.mark.asyncio
async def test_agent_reports_query_failure_without_data(tmp_path) -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(500, json={"error": {"message": "down"}})

    model = ToolCallingFakeModel(responses=[
        tool_call(),
        AIMessage(content="查询失败，请稍后重试。"),
    ])
    assistant = FamilyAssistant(
        settings(tmp_path),
        SessionStore(str(tmp_path / "assistant.db")),
        client=FRMClient("http://frm.test", transport=httpx.MockTransport(handler)),
        model=model,
    )

    answer, _ = await assistant.respond("备用电池在哪里？", token="token-a")
    assert "查询失败" in answer
    assert "电池" not in answer
