import hashlib

import aiosqlite
import pytest

from family_assistant.sessions import SessionAccessDenied, SessionStore


def owner(value: str) -> str:
    return hashlib.sha256(value.encode()).hexdigest()


@pytest.mark.asyncio
async def test_session_history_is_isolated_by_owner(tmp_path) -> None:
    store = SessionStore(str(tmp_path / "assistant.db"))
    owner_a = owner("token-a")
    owner_b = owner("token-b")

    session_id = await store.ensure_session("shared-session", owner_a)
    assert session_id == "shared-session"
    await store.append_message(session_id, owner_a, "human", "电池在哪里？")
    await store.append_message(session_id, owner_a, "assistant", "在储藏室。")

    messages = await store.messages(session_id, owner_a)
    assert [m["content"] for m in messages] == ["电池在哪里？", "在储藏室。"]

    # Same requested id under another token must not expose the first family's history.
    other_session = await store.ensure_session("shared-session", owner_b)
    assert other_session != "shared-session"
    assert await store.messages(other_session, owner_b) == []
    assert await store.messages("shared-session", owner_b) == []

    with pytest.raises(SessionAccessDenied):
        await store.append_message("shared-session", owner_b, "human", "越权")


@pytest.mark.asyncio
async def test_session_cleanup_removes_expired_history(tmp_path) -> None:
    path = tmp_path / "assistant.db"
    store = SessionStore(str(path), ttl_minutes=60)
    owner_a = owner("token-a")
    session_id = await store.ensure_session("session-1", owner_a)
    await store.append_message(session_id, owner_a, "human", "旧消息")

    async with aiosqlite.connect(path) as db:
        await db.execute(
            "UPDATE assistant_sessions SET updated_at = '2000-01-01T00:00:00Z' WHERE id = ?",
            (session_id,),
        )
        await db.commit()

    await store.cleanup()
    assert await store.messages(session_id, owner_a) == []
