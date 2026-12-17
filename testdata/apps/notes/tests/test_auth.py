from fastapi.testclient import TestClient


def test_health_answers_ok(client: TestClient) -> None:
    r = client.get("/health")
    assert r.status_code == 200
    assert r.json() == {"status": "ok"}


def test_login_page_has_an_email_and_password_field(client: TestClient) -> None:
    r = client.get("/login")
    assert r.status_code == 200
    assert 'name="email"' in r.text
    assert 'type="password"' in r.text


def test_notes_page_sends_a_signed_out_visitor_to_login(client: TestClient) -> None:
    r = client.get("/", follow_redirects=False)
    assert r.status_code == 303
    assert r.headers["location"] == "/login"


def test_wrong_password_is_refused(client: TestClient) -> None:
    r = client.post("/login", data={"email": "alice@fc.test", "password": "nope"})
    assert r.status_code == 401
    assert "Wrong email or password." in r.text
    assert "notes_session" not in client.cookies


def test_signing_in_shows_the_users_notes_page(alice: TestClient) -> None:
    r = alice.get("/")
    assert r.status_code == 200
    assert "My notes" in r.text
    assert "Alice" in r.text


def test_email_is_matched_without_case(client: TestClient) -> None:
    r = client.post(
        "/login",
        data={"email": "Alice@FC.test", "password": "alice-test-pw"},
        follow_redirects=False,
    )
    assert r.status_code == 303


def test_signing_out_ends_the_session(alice: TestClient) -> None:
    r = alice.post("/logout", follow_redirects=False)
    assert r.status_code == 303
    assert alice.get("/api/me").status_code == 401


def test_api_needs_a_session(client: TestClient) -> None:
    assert client.get("/api/notes").status_code == 401
    assert client.post("/api/notes", json={"title": "x"}).status_code == 401


def test_api_me_names_the_user(alice: TestClient) -> None:
    assert alice.get("/api/me").json() == {"email": "alice@fc.test", "name": "Alice"}


def test_pages_send_security_headers(client: TestClient) -> None:
    r = client.get("/login")
    assert r.headers["x-content-type-options"] == "nosniff"
    assert "default-src 'self'" in r.headers["content-security-policy"]


def test_session_is_visible_when_the_redirect_is_sent(tmp_path, request) -> None:
    from fastapi import Request
    from notes import db, store
    from notes.app import create_app
    from sqlalchemy import create_engine

    engine = create_engine(f"sqlite:///{tmp_path / 'login.db'}")
    request.addfinalizer(engine.dispose)
    db.migrate(engine)
    with engine.begin() as conn:
        store.upsert_user(conn, "alice@fc.test", "Alice", "test-only")
    app = create_app(engine)

    @app.middleware("http")
    async def check_redirect(request: Request, call_next):
        response = await call_next(request)
        if response.status_code == 303:
            # The browser can follow the redirect on another connection immediately.
            with engine.connect() as reader:
                assert reader.execute(db.sessions.select()).first() is not None
        return response

    with TestClient(app) as client:
        response = client.post(
            "/login",
            data={"email": "alice@fc.test", "password": "test-only"},
            follow_redirects=False,
        )
        assert response.status_code == 303
