from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any

import httpx


class APIError(Exception):
    """Base error for safe, user-facing business API failures."""

    def __init__(self, message: str, status_code: int | None = None) -> None:
        super().__init__(message)
        self.safe_message = message
        self.status_code = status_code


class AuthError(APIError):
    """The bearer token was missing, invalid, or revoked."""


class QueryError(APIError):
    """The business API could not complete a read query."""


@dataclass
class ItemList:
    items: list[dict[str, Any]] = field(default_factory=list)
    page: int = 1
    page_size: int = 20
    total: int = 0

    def to_dict(self) -> dict[str, Any]:
        return {
            "items": self.items,
            "page": self.page,
            "page_size": self.page_size,
            "total": self.total,
        }


class FRMClient:
    """Thin async client for the Go business API."""

    def __init__(
        self,
        base_url: str,
        timeout_seconds: float = 15.0,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout_seconds = timeout_seconds
        self.transport = transport

    async def search_items(
        self,
        token: str,
        name: str = "",
        category: str = "",
        location: str = "",
        page: int = 1,
        page_size: int = 20,
    ) -> ItemList:
        params = _compact(
            {
                "name": name,
                "category": category,
                "location": location,
                "page": page,
                "page_size": page_size,
            }
        )
        return await self._get("/api/v1/items", token, params)

    async def list_expiring_items(
        self,
        token: str,
        within_days: int = 30,
        category: str = "",
        page: int = 1,
        page_size: int = 20,
    ) -> ItemList:
        params = _compact(
            {
                "within_days": within_days,
                "category": category,
                "page": page,
                "page_size": page_size,
            }
        )
        return await self._get("/api/v1/items/expiring", token, params)

    async def _get(self, path: str, token: str, params: dict[str, Any]) -> ItemList:
        headers = {
            "Authorization": f"Bearer {token}",
            "Accept": "application/json",
        }
        try:
            async with httpx.AsyncClient(
                base_url=self.base_url,
                timeout=self.timeout_seconds,
                transport=self.transport,
            ) as client:
                response = await client.get(path, params=params, headers=headers)
        except httpx.TimeoutException as exc:
            raise QueryError("查询业务服务超时，请稍后重试") from exc
        except httpx.HTTPError as exc:
            raise QueryError("无法连接业务服务，请稍后重试") from exc

        if response.status_code in (401, 403):
            raise AuthError("认证失败，请检查家庭访问令牌", response.status_code)
        if response.status_code >= 500:
            raise QueryError("业务服务暂时不可用，请稍后重试", response.status_code)
        if response.status_code >= 400:
            raise QueryError(_error_message(response), response.status_code)

        try:
            payload = response.json()
        except ValueError as exc:
            raise QueryError("业务服务返回了无法解析的数据", response.status_code) from exc

        data = payload.get("data") or {}
        return ItemList(
            items=list(data.get("items") or []),
            page=int(data.get("page") or 1),
            page_size=int(data.get("page_size") or 20),
            total=int(data.get("total") or 0),
        )


def _compact(values: dict[str, Any]) -> dict[str, Any]:
    return {
        key: value
        for key, value in values.items()
        if value is not None and value != ""
    }


def _error_message(response: httpx.Response) -> str:
    try:
        payload = response.json()
        message = (payload.get("error") or {}).get("message")
        if message:
            return str(message)
    except ValueError:
        pass
    return "查询参数无效"
