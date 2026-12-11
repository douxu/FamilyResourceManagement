from __future__ import annotations

import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any

import aiosqlite


class SessionAccessDenied(Exception):
    """Raised when a session is accessed with a different token owner."""


class SessionStore:
    """SQLite-backed conversation history isolated by token owner hash."""

    def __init__(
        self,
        path: str,
        ttl_minutes: int = 60,
        history_limit: int = 20,
    ) -> None:
        self.path = path
        self.ttl_minutes = ttl_minutes
        self.history_limit = history_limit
        if path != ":memory:" and not path.startswith("file:"):
            Path(path).parent.mkdir(parents=True, exist_ok=True)

    async def ensure_session(self, session_id: str | None, owner_hash: str) -> str:
        now = _now()
        async with aiosqlite.connect(self.path) as db:
            await _prepare(db)
            await _cleanup(db, self._cutoff())

            if session_id:
                row = await _fetchone(
                    db,
                    "SELECT owner_hash FROM assistant_sessions WHERE id = ?",
                    (session_id,),
                )
                if row is None:
                    await db.execute(
                        "INSERT INTO assistant_sessions (id, owner_hash, created_at, updated_at) VALUES (?, ?, ?, ?)",
                        (session_id, owner_hash, now, now),
                    )
                    await db.commit()
                    return session_id
                if row[0] == owner_hash:
                    await db.execute(
                        "UPDATE assistant_sessions SET updated_at = ? WHERE id = ?",
                        (now, session_id),
                    )
                    await db.commit()
                    return session_id

                # Never reuse a session id from another token; create a fresh one.
                session_id = uuid.uuid4().hex

            new_id = session_id or uuid.uuid4().hex
            await db.execute(
                "INSERT INTO assistant_sessions (id, owner_hash, created_at, updated_at) VALUES (?, ?, ?, ?)",
                (new_id, owner_hash, now, now),
            )
            await db.commit()
            return new_id

    async def messages(self, session_id: str, owner_hash: str) -> list[dict[str, str]]:
        async with aiosqlite.connect(self.path) as db:
            await _prepare(db)
            owner = await _fetchone(
                db,
                "SELECT owner_hash FROM assistant_sessions WHERE id = ?",
                (session_id,),
            )
            if owner is None or owner[0] != owner_hash:
                return []

            rows = await _fetchall(
                db,
                """
SELECT role, content
FROM (
    SELECT id, role, content
    FROM assistant_messages
    WHERE session_id = ?
    ORDER BY id DESC
    LIMIT ?
)
ORDER BY id ASC
""",
                (session_id, self.history_limit),
            )
            return [{"role": row[0], "content": row[1]} for row in rows]

    async def append_message(
        self,
        session_id: str,
        owner_hash: str,
        role: str,
        content: str,
    ) -> None:
        now = _now()
        async with aiosqlite.connect(self.path) as db:
            await _prepare(db)
            owner = await _fetchone(
                db,
                "SELECT owner_hash FROM assistant_sessions WHERE id = ?",
                (session_id,),
            )
            if owner is None or owner[0] != owner_hash:
                raise SessionAccessDenied("session does not belong to this family")

            await db.execute(
                "INSERT INTO assistant_messages (session_id, role, content, created_at) VALUES (?, ?, ?, ?)",
                (session_id, role, content, now),
            )
            await db.execute(
                "UPDATE assistant_sessions SET updated_at = ? WHERE id = ?",
                (now, session_id),
            )
            await db.execute(
                """
DELETE FROM assistant_messages
WHERE session_id = ?
  AND id NOT IN (
      SELECT id FROM assistant_messages
      WHERE session_id = ?
      ORDER BY id DESC
      LIMIT ?
  )
""",
                (session_id, session_id, self.history_limit),
            )
            await db.commit()

    async def cleanup(self) -> None:
        async with aiosqlite.connect(self.path) as db:
            await _prepare(db)
            await _cleanup(db, self._cutoff())
            await db.commit()

    def _cutoff(self) -> str:
        cutoff = datetime.now(timezone.utc) - timedelta(minutes=self.ttl_minutes)
        return cutoff.strftime("%Y-%m-%dT%H:%M:%SZ")


async def _prepare(db: aiosqlite.Connection) -> None:
    await db.execute("PRAGMA journal_mode=WAL")
    await db.execute(
        """
CREATE TABLE IF NOT EXISTS assistant_sessions (
    id         TEXT PRIMARY KEY,
    owner_hash TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
)"""
    )
    await db.execute(
        """
CREATE TABLE IF NOT EXISTS assistant_messages (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL,
    role       TEXT NOT NULL,
    content    TEXT NOT NULL,
    created_at TEXT NOT NULL
)"""
    )
    await db.execute(
        "CREATE INDEX IF NOT EXISTS idx_assistant_messages_session ON assistant_messages (session_id, id)"
    )
    await db.commit()


async def _cleanup(db: aiosqlite.Connection, cutoff: str) -> None:
    await db.execute(
        "DELETE FROM assistant_messages WHERE session_id IN (SELECT id FROM assistant_sessions WHERE updated_at < ?)",
        (cutoff,),
    )
    await db.execute(
        "DELETE FROM assistant_sessions WHERE updated_at < ?",
        (cutoff,),
    )
    await db.commit()


async def _fetchone(db: aiosqlite.Connection, query: str, params: tuple[Any, ...]) -> Any:
    cursor = await db.execute(query, params)
    try:
        return await cursor.fetchone()
    finally:
        await cursor.close()


async def _fetchall(db: aiosqlite.Connection, query: str, params: tuple[Any, ...]) -> list[Any]:
    cursor = await db.execute(query, params)
    try:
        return list(await cursor.fetchall())
    finally:
        await cursor.close()


def _now() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
