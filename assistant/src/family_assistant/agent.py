from __future__ import annotations

import hashlib
from typing import Any

from langchain.agents import create_agent
from langchain_core.language_models import BaseChatModel
from langchain_core.messages import AIMessage, BaseMessage, HumanMessage
from langchain_deepseek import ChatDeepSeek

from .api_client import AuthError, FRMClient, QueryError
from .config import Settings
from .prompts import SYSTEM_PROMPT
from .sessions import SessionStore
from .tools import build_tools


class AssistantError(Exception):
    """A safe error suitable for returning to the MCP caller."""

    def __init__(self, message: str) -> None:
        super().__init__(message)
        self.safe_message = message


class FamilyAssistant:
    """Single LangChain agent bound to the current family token."""

    def __init__(
        self,
        settings: Settings,
        sessions: SessionStore,
        client: FRMClient | None = None,
        model: BaseChatModel | None = None,
    ) -> None:
        self.settings = settings
        self.sessions = sessions
        self.client = client or FRMClient(
            base_url=settings.frm_base_url,
            timeout_seconds=settings.request_timeout_seconds,
        )
        self._model = model

    async def respond(
        self,
        message: str,
        token: str,
        session_id: str | None = None,
        opencode_session_id: str | None = None,
    ) -> tuple[str, str]:
        token = (token or "").strip()
        if not token:
            raise AuthError("认证失败，请配置家庭访问令牌")

        owner_hash = _owner_hash(token)
        effective_session = session_id or opencode_session_id
        session_id = await self.sessions.ensure_session(effective_session, owner_hash)
        history = await self.sessions.messages(session_id, owner_hash)

        messages = _history_messages(history)
        messages.append(HumanMessage(content=message))

        tools = build_tools(self.client, token)
        agent = create_agent(
            self._get_model(),
            tools=tools,
            system_prompt=SYSTEM_PROMPT,
        )

        try:
            result = await agent.ainvoke({"messages": messages})
        except (AuthError, QueryError):
            raise
        except Exception as exc:  # noqa: BLE001 - normalize provider/tool failures
            raise AssistantError("查询失败，请稍后重试") from exc

        answer = _extract_answer(result)
        if not answer.strip():
            answer = "本次查询没有获得可用的结果。"

        await self.sessions.append_message(session_id, owner_hash, "human", message)
        await self.sessions.append_message(session_id, owner_hash, "assistant", answer)
        return answer, session_id

    def _get_model(self) -> BaseChatModel:
        if self._model is not None:
            return self._model
        if not self.settings.deepseek_api_key:
            raise AssistantError("服务未配置 DEEPSEEK_API_KEY，暂时无法回答")
        self._model = ChatDeepSeek(
            model=self.settings.deepseek_model,
            api_key=self.settings.deepseek_api_key,
            temperature=0,
            timeout=self.settings.request_timeout_seconds,
            max_retries=1,
        )
        return self._model


def _owner_hash(token: str) -> str:
    return hashlib.sha256(token.encode("utf-8")).hexdigest()


def _history_messages(history: list[dict[str, str]]) -> list[BaseMessage]:
    messages: list[BaseMessage] = []
    for entry in history:
        content = entry.get("content", "")
        if entry.get("role") == "human":
            messages.append(HumanMessage(content=content))
        else:
            messages.append(AIMessage(content=content))
    return messages


def _extract_answer(result: Any) -> str:
    if not isinstance(result, dict):
        return str(result)
    messages = result.get("messages")
    if not messages:
        return ""
    content = messages[-1].content
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        parts: list[str] = []
        for block in content:
            if isinstance(block, str):
                parts.append(block)
            elif isinstance(block, dict) and block.get("type") == "text":
                parts.append(str(block.get("text", "")))
        return "".join(parts)
    return str(content)
