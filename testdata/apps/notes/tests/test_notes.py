from fastapi.testclient import TestClient


def add(c: TestClient, title: str, body: str = "") -> dict:
    r = c.post("/api/notes", json={"title": title, "body": body})
    assert r.status_code == 201, r.text
    return r.json()


def test_api_creates_and_lists_a_note(alice: TestClient) -> None:
    note = add(alice, "Groceries", "Milk and bread")
    assert note["title"] == "Groceries"
    assert note["body"] == "Milk and bread"
    listed = alice.get("/api/notes").json()
    assert [n["id"] for n in listed] == [note["id"]]


def test_api_lists_the_newest_change_first(alice: TestClient) -> None:
    first = add(alice, "First")
    second = add(alice, "Second")
    assert [n["id"] for n in alice.get("/api/notes").json()] == [second["id"], first["id"]]
    alice.put(f"/api/notes/{first['id']}", json={"title": "First, edited"})
    assert [n["id"] for n in alice.get("/api/notes").json()] == [first["id"], second["id"]]


def test_api_refuses_a_note_without_a_title(alice: TestClient) -> None:
    assert alice.post("/api/notes", json={"title": "   ", "body": "x"}).status_code == 422
    assert alice.post("/api/notes", json={"body": "x"}).status_code == 422


def test_api_updates_a_note(alice: TestClient) -> None:
    note = add(alice, "Draft", "v1")
    r = alice.put(f"/api/notes/{note['id']}", json={"title": "Final", "body": "v2"})
    assert r.status_code == 200
    assert alice.get(f"/api/notes/{note['id']}").json()["body"] == "v2"
    assert r.json()["title"] == "Final"


def test_users_see_only_their_own_notes(alice: TestClient, bob: TestClient) -> None:
    note = add(alice, "Alice's secret")
    assert bob.get("/api/notes").json() == []
    assert bob.get(f"/api/notes/{note['id']}").status_code == 404
    assert bob.put(f"/api/notes/{note['id']}", json={"title": "mine"}).status_code == 404
    assert bob.get(f"/notes/{note['id']}").status_code == 404
    assert alice.get(f"/api/notes/{note['id']}").json()["title"] == "Alice's secret"


def test_the_form_adds_a_note_to_the_page(alice: TestClient) -> None:
    r = alice.post("/notes", data={"title": "Call the plumber", "body": "Tuesday 9am"})
    assert r.status_code == 200  # followed the redirect back to the list
    assert "Call the plumber" in r.text
    assert "Tuesday 9am" in r.text


def test_the_form_refuses_an_empty_title(alice: TestClient) -> None:
    r = alice.post("/notes", data={"title": "  ", "body": "orphan"})
    assert r.status_code == 400
    assert "A note needs a title." in r.text
    assert alice.get("/api/notes").json() == []


def test_the_edit_page_saves_changes(alice: TestClient) -> None:
    note = add(alice, "Typo", "teh body")
    page = alice.get(f"/notes/{note['id']}")
    assert page.status_code == 200
    assert 'value="Typo"' in page.text
    r = alice.post(f"/notes/{note['id']}", data={"title": "Fixed", "body": "the body"})
    assert r.status_code == 200
    assert "Fixed" in r.text
    assert alice.get(f"/api/notes/{note['id']}").json()["body"] == "the body"


def test_note_text_is_escaped_on_the_page(alice: TestClient) -> None:
    add(alice, "<script>alert(1)</script>")
    r = alice.get("/")
    assert "<script>alert(1)</script>" not in r.text
    assert "&lt;script&gt;" in r.text
