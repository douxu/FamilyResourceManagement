from types import SimpleNamespace

import pytest

from family_assistant import mcp_server


class FakeAssistant:
    async def respond(self, message, token, session_id=None, opencode_session_id=None):
        FakeAssistant.last = {
            "message": message,
            "token": token,
            "session_id": session_id,
            "opencode_session_id": opencode_session_id,
        }
        return "备用电池在储藏室。", "session-1"


@pytest.mark.asyncio
async def test_mcp_exposes_management_tool() -> None:
    tools = await mcp_server.mcp.list_tools()
    assert [tool.name for tool in tools] == ["management"]
    schema = tools[0].inputSchema
    assert set(schema["properties"]) == {"message", "session_id"}
    assert schema["required"] == ["message"]


@pytest.mark.asyncio
async def test_mcp_missing_token_returns_auth_failure(monkeypatch) -> None:
    monkeypatch.delenv("FRM_API_TOKEN", raising=False)
    _, structured = await mcp_server.mcp.call_tool("management", {"message": "你好"})
    assert "认证失败" in structured["answer"]
    assert structured["session_id"] == ""


@pytest.mark.asyncio
async def test_mcp_valid_token_and_session(monkeypatch) -> None:
    monkeypatch.setenv("FRM_API_TOKEN", "token-a")
    fake = FakeAssistant()
    monkeypatch.setattr(mcp_server, "assistant", fake)

    _, structured = await mcp_server.mcp.call_tool(
        "management",
        {"message": "备用电池在哪里？", "session_id": "session-1"},
    )
    assert structured["answer"] == "备用电池在储藏室。"
    assert structured["session_id"] == "session-1"
    assert fake.last["token"] == "token-a"
    assert fake.last["session_id"] == "session-1"


def test_extract_token_from_header() -> None:
    ctx = SimpleNamespace(
        request_context=SimpleNamespace(
            request=SimpleNamespace(headers={"authorization": "Bearer header-token"}),
            meta=None,
        )
    )
    assert mcp_server._extract_token(ctx) == "header-token"


def test_opencode_session_meta() -> None:
    ctx = SimpleNamespace(
        request_context=SimpleNamespace(
            request=None,
            meta=SimpleNamespace(
                model_dump=lambda by_alias=True: {
                    "ai.opencode/sessionID": "ses-123"
                }
            ),
        )
    )
    assert mcp_server._opencode_session_id(ctx) == "ses-123"
