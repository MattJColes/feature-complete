"""Fixtures: the app on a fresh in-memory database, and signed-in clients.

The tests need no Postgres: SQLAlchemy runs the same queries on SQLite.
"""

from collections.abc import Callable, Iterator

import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from notes import db, store
from notes.app import create_app

PASSWORDS = {"alice@fc.test": "alice-test-pw", "bob@fc.test": "bob-test-pw"}


@pytest.fixture
def app() -> Iterator[FastAPI]:
    engine = db.memory_engine()
    db.migrate(engine)
    with engine.begin() as conn:
        for email, password in PASSWORDS.items():
            store.upsert_user(conn, email, email.split("@")[0].title(), password)
    yield create_app(engine)
    engine.dispose()


@pytest.fixture
def client(app: FastAPI) -> Iterator[TestClient]:
    """A client that has not signed in."""
    with TestClient(app) as c:
        yield c


@pytest.fixture
def sign_in(app: FastAPI) -> Iterator[Callable[[str], TestClient]]:
    """Returns a client signed in as the given user."""
    clients = []

    def _sign_in(email: str) -> TestClient:
        c = TestClient(app)
        r = c.post(
            "/login",
            data={"email": email, "password": PASSWORDS[email]},
            follow_redirects=False,
        )
        assert r.status_code == 303, r.text
        clients.append(c)
        return c

    yield _sign_in
    for c in clients:
        c.close()


@pytest.fixture
def alice(sign_in: Callable[[str], TestClient]) -> TestClient:
    return sign_in("alice@fc.test")


@pytest.fixture
def bob(sign_in: Callable[[str], TestClient]) -> TestClient:
    return sign_in("bob@fc.test")
