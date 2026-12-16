"""Reads and writes users, sessions and notes."""

import hashlib
import hmac
import secrets
from datetime import UTC, datetime
from typing import Any

from sqlalchemy import Connection, delete, func, insert, select, update

from notes.db import notes, sessions, users

_ITERATIONS = 100_000


def hash_password(password: str) -> str:
    salt = secrets.token_hex(16)
    digest = hashlib.pbkdf2_hmac("sha256", password.encode(), salt.encode(), _ITERATIONS)
    return f"pbkdf2_sha256${_ITERATIONS}${salt}${digest.hex()}"


def check_password(password: str, stored: str) -> bool:
    try:
        _, iterations, salt, want = stored.split("$")
        digest = hashlib.pbkdf2_hmac("sha256", password.encode(), salt.encode(), int(iterations))
    except ValueError:
        return False
    return hmac.compare_digest(digest.hex(), want)


def now() -> datetime:
    return datetime.now(UTC)


def upsert_user(conn: Connection, email: str, name: str, password: str) -> int:
    """Create the user, or reset the name and password of one that exists."""
    email = email.strip().lower()
    found = conn.scalar(select(users.c.id).where(users.c.email == email))
    values = {"name": name, "password_hash": hash_password(password)}
    if found is not None:
        conn.execute(update(users).where(users.c.id == found).values(**values))
        return found
    return conn.execute(insert(users).values(email=email, **values)).inserted_primary_key[0]


def authenticate(conn: Connection, email: str, password: str) -> dict[str, Any] | None:
    row = conn.execute(select(users).where(users.c.email == email.strip().lower())).mappings()
    user = row.first()
    if user is None or not check_password(password, user["password_hash"]):
        return None
    return dict(user)


def start_session(conn: Connection, user_id: int) -> str:
    token = secrets.token_urlsafe(32)
    conn.execute(insert(sessions).values(token=token, user_id=user_id, created_at=now()))
    return token


def end_session(conn: Connection, token: str) -> None:
    conn.execute(delete(sessions).where(sessions.c.token == token))


def session_user(conn: Connection, token: str) -> dict[str, Any] | None:
    query = (
        select(users.c.id, users.c.email, users.c.name)
        .join(sessions, sessions.c.user_id == users.c.id)
        .where(sessions.c.token == token)
    )
    user = conn.execute(query).mappings().first()
    return dict(user) if user else None


def list_notes(conn: Connection, user_id: int) -> list[dict[str, Any]]:
    """The user's notes, most recently changed first."""
    query = (
        select(notes)
        .where(notes.c.user_id == user_id)
        .order_by(notes.c.updated_at.desc(), notes.c.id.desc())
    )
    return [dict(n) for n in conn.execute(query).mappings()]


def count_notes(conn: Connection, user_id: int) -> int:
    return conn.scalar(select(func.count()).select_from(notes).where(notes.c.user_id == user_id))


def get_note(conn: Connection, user_id: int, note_id: int) -> dict[str, Any] | None:
    query = select(notes).where(notes.c.id == note_id, notes.c.user_id == user_id)
    note = conn.execute(query).mappings().first()
    return dict(note) if note else None


def create_note(conn: Connection, user_id: int, title: str, body: str) -> dict[str, Any]:
    at = now()
    values = {"user_id": user_id, "title": title, "body": body, "created_at": at, "updated_at": at}
    note_id = conn.execute(insert(notes).values(**values)).inserted_primary_key[0]
    return {"id": note_id, **values}


def update_note(
    conn: Connection, user_id: int, note_id: int, title: str, body: str
) -> dict[str, Any] | None:
    result = conn.execute(
        update(notes)
        .where(notes.c.id == note_id, notes.c.user_id == user_id)
        .values(title=title, body=body, updated_at=now())
    )
    if result.rowcount == 0:
        return None
    return get_note(conn, user_id, note_id)
