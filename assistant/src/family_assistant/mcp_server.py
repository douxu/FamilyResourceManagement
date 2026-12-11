from __future__ import annotations

import os
from typing import Any

from mcp.server.fastmcp import Context, FastMCP
from starlette.requests import Request
from starlette.responses import JSONResponse

from .agent import AssistantError, FamilyAssistant
from .api_client import AuthError
from .config import get_settings
from .sessions import SessionStore

settings = get_settings()
sessions = SessionStore(
    path=settings.assistant_db_path,
    ttl_minutes=settings.session_ttl_minutes,
    history_limit=settings.session_history_limit,
)
assistant = FamilyAssistant(settings, sessions)

mcp = FastMCP(
    "family_assistant",
    instructions="家庭资源查询助手。只读查询当前家庭的物品和临期物品。",
    host=settings.mcp_host,
    port=settings.mcp_port,
    streamable_http_path="/mcp",
)


@mcp.custom_route("/healthz", methods=["GET"])
async def health(_: Request) -> JSONResponse:
    return JSONResponse({"status": "ok"})


@mcp.tool(
    name="management",
    description="用自然语言查询当前家庭的物品位置、数量和临期物品。",
)
async def management(
    message: str,
    session_id: str | None = None,
    ctx: Context = None,  # type: ignore[assignment]
) -> dict[str, str]:
    token = _extract_token(ctx)
    if not token:
        return {
            "answer": "认证失败，请在 OpenCode MCP 配置中提供家庭访问令牌。",
            "session_id": "",
        }

    opencode_session_id = _opencode_session_id(ctx)
    try:
        answer, resolved_session = await assistant.respond(
            message=message,
            token=token,
            session_id=session_id,
            opencode_session_id=opencode_session_id,
        )
        return {"answer": answer, "session_id": resolved_session}
    except (AuthError, AssistantError) as exc:
        return {"answer": exc.safe_message, "session_id": session_id or ""}
    except Exception:  # noqa: BLE001 - MCP must never expose a traceback
        return {"answer": "查询失败，请稍后重试。", "session_id": session_id or ""}


def _extract_token(ctx: Context | None) -> str:
    if ctx is not None:
        try:
            request = getattr(ctx.request_context, "request", None)
            headers = getattr(request, "headers", None)
            if headers is not None:
                header = headers.get("authorization", "")
                if header.lower().startswith("bearer "):
                    token = header[7:].strip()
                    if token:
                        return token
        except (ValueError, AttributeError):
            pass
    return os.getenv("FRM_API_TOKEN", "").strip()


def _opencode_session_id(ctx: Context | None) -> str | None:
    if ctx is None:
        return None
    try:
        meta = getattr(ctx.request_context, "meta", None)
        if meta is None:
            return None
        if hasattr(meta, "model_dump"):
            data: dict[str, Any] = meta.model_dump(by_alias=True)
        else:
            data = dict(meta)
        return (
            data.get("ai.opencode/sessionID")
            or data.get("ai.opencode/sessionid")
            or None
        )
    except (ValueError, AttributeError, TypeError):
        return None


def main() -> None:
    mcp.run(transport="streamable-http")


if __name__ == "__main__":
    main()
