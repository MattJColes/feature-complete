from collections.abc import Iterator

import pytest
from notes import db, store
from notes.seed import seed
from sqlalchemy import Engine


@pytest.fixture
def engine() -> Iterator[Engine]:
    e = db.memory_engine()
    db.migrate(e)
    yield e
    e.dispose()


@pytest.fixture
def passwords(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("FC_ALICE_PW", "alice-seed-pw")
    monkeypatch.setenv("FC_BOB_PW", "bob-seed-pw")


@pytest.mark.usefixtures("passwords")
def test_seed_creates_the_users_and_their_notes(engine: Engine) -> None:
    assert seed(engine) == ["alice@fc.test: notes added: 4", "bob@fc.test: notes added: 1"]
    with engine.begin() as conn:
        alice = store.authenticate(conn, "alice@fc.test", "alice-seed-pw")
        assert alice is not None
        titles = {n["title"] for n in store.list_notes(conn, alice["id"])}
    assert titles == {"Groceries", "Weekend trip", "Team meeting", "Reading list"}


@pytest.mark.usefixtures("passwords")
def test_seed_runs_twice_without_duplicating_notes(engine: Engine) -> None:
    seed(engine)
    assert seed(engine) == ["alice@fc.test: notes added: 0", "bob@fc.test: notes added: 0"]


def test_seed_needs_the_passwords(engine: Engine, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("FC_ALICE_PW", raising=False)
    with pytest.raises(RuntimeError, match="FC_ALICE_PW"):
        seed(engine)


def test_migrate_applies_each_migration_once(engine: Engine) -> None:
    assert db.migrate(engine) == []
