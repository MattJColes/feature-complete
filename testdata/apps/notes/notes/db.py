"""The notes database: its tables, its migrations and the engine."""

import os
from collections.abc import Callable

from sqlalchemy import (
    Column,
    Connection,
    DateTime,
    Engine,
    ForeignKey,
    Integer,
    MetaData,
    String,
    Table,
    Text,
    create_engine,
    insert,
    select,
)
from sqlalchemy.pool import StaticPool

metadata = MetaData()

users = Table(
    "users",
    metadata,
    Column("id", Integer, primary_key=True),
    Column("email", String(255), nullable=False, unique=True),
    Column("name", String(100), nullable=False),
    Column("password_hash", String(255), nullable=False),
)

sessions = Table(
    "sessions",
    metadata,
    Column("token", String(64), primary_key=True),
    Column("user_id", Integer, ForeignKey("users.id", ondelete="CASCADE"), nullable=False),
    Column("created_at", DateTime(timezone=True), nullable=False),
)

notes = Table(
    "notes",
    metadata,
    Column("id", Integer, primary_key=True),
    Column("user_id", Integer, ForeignKey("users.id", ondelete="CASCADE"), nullable=False),
    Column("title", String(200), nullable=False),
    Column("body", Text, nullable=False),
    Column("created_at", DateTime(timezone=True), nullable=False),
    Column("updated_at", DateTime(timezone=True), nullable=False),
)


def engine_from_env() -> Engine:
    """The engine for DATABASE_URL."""
    url = os.environ.get("DATABASE_URL")
    if not url:
        raise RuntimeError("DATABASE_URL is not set")
    return create_engine(url, pool_pre_ping=True)


def memory_engine() -> Engine:
    """An in-memory SQLite engine, shared across threads, for the tests."""
    return create_engine(
        "sqlite+pysqlite://",
        connect_args={"check_same_thread": False},
        poolclass=StaticPool,
    )


def _create_tables(conn: Connection) -> None:
    # The tables as the first migration made them. Later migrations alter
    # them, so this is a snapshot, not the metadata above.
    snapshot = MetaData()
    Table(
        "users",
        snapshot,
        Column("id", Integer, primary_key=True),
        Column("email", String(255), nullable=False, unique=True),
        Column("name", String(100), nullable=False),
        Column("password_hash", String(255), nullable=False),
    )
    Table(
        "sessions",
        snapshot,
        Column("token", String(64), primary_key=True),
        Column("user_id", Integer, ForeignKey("users.id", ondelete="CASCADE"), nullable=False),
        Column("created_at", DateTime(timezone=True), nullable=False),
    )
    Table(
        "notes",
        snapshot,
        Column("id", Integer, primary_key=True),
        Column("user_id", Integer, ForeignKey("users.id", ondelete="CASCADE"), nullable=False),
        Column("title", String(200), nullable=False),
        Column("body", Text, nullable=False),
        Column("created_at", DateTime(timezone=True), nullable=False),
        Column("updated_at", DateTime(timezone=True), nullable=False),
    )
    snapshot.create_all(conn)


# MIGRATIONS run in order, once each. Add new ones at the end.
MIGRATIONS: list[tuple[str, Callable[[Connection], None]]] = [
    ("0001_create_tables", _create_tables),
]

_applied = Table(
    "schema_migrations",
    MetaData(),
    Column("name", String(100), primary_key=True),
)


def migrate(engine: Engine) -> list[str]:
    """Apply the migrations not yet applied and return their names."""
    done = []
    with engine.begin() as conn:
        _applied.create(conn, checkfirst=True)
        applied = set(conn.scalars(select(_applied.c.name)))
        for name, step in MIGRATIONS:
            if name in applied:
                continue
            step(conn)
            conn.execute(insert(_applied).values(name=name))
            done.append(name)
    return done
