from __future__ import annotations

import json
from typing import Any

from langchain_core.tools import BaseTool, tool

from .api_client import APIError, FRMClient


def build_tools(client: FRMClient, token: str) -> list[BaseTool]:
    """Create tools bound to one request's token.

    The token is captured in the closure so it never appears in model-visible
    tool arguments or global state.
    """

    @tool
    async def search_items(
        name: str = "",
        category: str = "",
        location: str = "",
        page: int = 1,
        page_size: int = 20,
    ) -> str:
        """按名称、分类、位置查询当前家庭的物品。名称是模糊匹配。"""
        try:
            result = await client.search_items(
                token=token,
                name=name,
                category=category,
                location=location,
                page=page,
                page_size=page_size,
            )
            return json.dumps(result.to_dict(), ensure_ascii=False)
        except APIError as exc:
            return _error_payload(exc)

    @tool
    async def list_expiring_items(
        within_days: int = 30,
        category: str = "",
        page: int = 1,
        page_size: int = 20,
    ) -> str:
        """查询当前家庭中指定天数内到期的物品。within_days 默认 30 天。"""
        try:
            result = await client.list_expiring_items(
                token=token,
                within_days=within_days,
                category=category,
                page=page,
                page_size=page_size,
            )
            return json.dumps(result.to_dict(), ensure_ascii=False)
        except APIError as exc:
            return _error_payload(exc)

    return [search_items, list_expiring_items]


def _error_payload(exc: APIError) -> str:
    payload: dict[str, Any] = {
        "error": exc.safe_message,
        "items": [],
        "total": 0,
    }
    if exc.status_code is not None:
        payload["status"] = exc.status_code
    return json.dumps(payload, ensure_ascii=False)
