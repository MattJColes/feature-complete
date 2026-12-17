"""The notes web app: server-rendered pages and a JSON API."""

from collections.abc import Iterator
from datetime import datetime
from pathlib import Path
from typing import Annotated, Any

from fastapi import Depends, FastAPI, Form, HTTPException, Request
from fastapi.responses import HTMLResponse, JSONResponse, RedirectResponse, Response
from fastapi.staticfiles import StaticFiles
from fastapi.templating import Jinja2Templates
from pydantic import BaseModel, Field, StringConstraints
from sqlalchemy import Connection, Engine, text

from notes import db, store

COOKIE = "notes_session"
TITLE_MAX = 200
BODY_MAX = 10_000

HERE = Path(__file__).parent
templates = Jinja2Templates(directory=HERE / "templates")

SECURITY_HEADERS = {
    "Content-Security-Policy": "default-src 'self'; frame-ancestors 'none'; form-action 'self'",
    "X-Content-Type-Options": "nosniff",
    "X-Frame-Options": "DENY",
    "Referrer-Policy": "same-origin",
}


class NoteIn(BaseModel):
    title: Annotated[
        str, StringConstraints(strip_whitespace=True, min_length=1, max_length=TITLE_MAX)
    ]
    body: str = Field(default="", max_length=BODY_MAX)


class NoteOut(BaseModel):
    id: int
    title: str
    body: str
    created_at: datetime
    updated_at: datetime


def create_app(engine: Engine | None = None) -> FastAPI:
    """The app, on engine or else on DATABASE_URL."""
    app = FastAPI(title="Notes", docs_url=None, redoc_url=None)
    app.state.engine = engine if engine is not None else db.engine_from_env()
    app.mount("/static", StaticFiles(directory=HERE / "static"), name="static")

    @app.middleware("http")
    async def security_headers(request: Request, call_next):
        response = await call_next(request)
        response.headers.update(SECURITY_HEADERS)
        return response

    _routes(app)
    return app


def _conn(request: Request) -> Iterator[Connection]:
    with request.app.state.engine.begin() as conn:
        yield conn


# Commit writes before a browser can follow a redirect on another connection.
Conn = Annotated[Connection, Depends(_conn, scope="function")]


def _user(request: Request, conn: Conn) -> dict[str, Any] | None:
    token = request.cookies.get(COOKIE)
    return store.session_user(conn, token) if token else None


User = Annotated[dict[str, Any] | None, Depends(_user)]


def _api_user(user: User) -> dict[str, Any]:
    if user is None:
        raise HTTPException(status_code=401, detail="not signed in")
    return user


ApiUser = Annotated[dict[str, Any], Depends(_api_user)]


def _to_login() -> RedirectResponse:
    return RedirectResponse("/login", status_code=303)


def _form_errors(title: str, body: str) -> list[str]:
    errors = []
    if not title:
        errors.append("A note needs a title.")
    if len(title) > TITLE_MAX:
        errors.append(f"A title is at most {TITLE_MAX} characters.")
    if len(body) > BODY_MAX:
        errors.append(f"A note is at most {BODY_MAX} characters.")
    return errors


def _routes(app: FastAPI) -> None:
    @app.get("/health")
    def health(request: Request) -> Response:
        try:
            with request.app.state.engine.connect() as conn:
                conn.execute(text("SELECT 1"))
        except Exception as err:  # any failure means not healthy
            return JSONResponse({"status": "unavailable", "error": type(err).__name__}, 503)
        return JSONResponse({"status": "ok"})

    @app.get("/login", response_class=HTMLResponse)
    def login_page(request: Request, user: User) -> Response:
        if user is not None:
            return RedirectResponse("/", status_code=303)
        return templates.TemplateResponse(request, "login.html", {"error": None, "email": ""})

    @app.post("/login")
    def login(
        request: Request,
        conn: Conn,
        email: Annotated[str, Form()] = "",
        password: Annotated[str, Form()] = "",
    ) -> Response:
        user = store.authenticate(conn, email, password)
        if user is None:
            context = {"error": "Wrong email or password.", "email": email}
            return templates.TemplateResponse(request, "login.html", context, status_code=401)
        response = RedirectResponse("/", status_code=303)
        response.set_cookie(
            COOKIE,
            store.start_session(conn, user["id"]),
            httponly=True,
            samesite="lax",
            # The demo serves plain HTTP, where a browser drops a Secure cookie.
            secure=request.url.scheme == "https",
        )
        return response

    @app.post("/logout")
    def logout(request: Request, conn: Conn) -> Response:
        token = request.cookies.get(COOKIE)
        if token:
            store.end_session(conn, token)
        response = _to_login()
        response.delete_cookie(COOKIE)
        return response

    @app.get("/", response_class=HTMLResponse)
    def notes_page(request: Request, conn: Conn, user: User) -> Response:
        if user is None:
            return _to_login()
        context = {"user": user, "notes": store.list_notes(conn, user["id"]), "errors": []}
        return templates.TemplateResponse(request, "notes.html", context)

    @app.post("/notes")
    def create_note_form(
        request: Request,
        conn: Conn,
        user: User,
        title: Annotated[str, Form()] = "",
        body: Annotated[str, Form()] = "",
    ) -> Response:
        if user is None:
            return _to_login()
        title = title.strip()
        errors = _form_errors(title, body)
        if errors:
            context = {"user": user, "notes": store.list_notes(conn, user["id"]), "errors": errors}
            return templates.TemplateResponse(request, "notes.html", context, status_code=400)
        store.create_note(conn, user["id"], title, body)
        return RedirectResponse("/", status_code=303)

    @app.get("/notes/{note_id}", response_class=HTMLResponse)
    def note_page(request: Request, note_id: int, conn: Conn, user: User) -> Response:
        if user is None:
            return _to_login()
        note = store.get_note(conn, user["id"], note_id)
        if note is None:
            raise HTTPException(status_code=404, detail="note not found")
        context = {"user": user, "note": note, "errors": []}
        return templates.TemplateResponse(request, "note.html", context)

    @app.post("/notes/{note_id}")
    def edit_note_form(
        request: Request,
        note_id: int,
        conn: Conn,
        user: User,
        title: Annotated[str, Form()] = "",
        body: Annotated[str, Form()] = "",
    ) -> Response:
        if user is None:
            return _to_login()
        note = store.get_note(conn, user["id"], note_id)
        if note is None:
            raise HTTPException(status_code=404, detail="note not found")
        title = title.strip()
        errors = _form_errors(title, body)
        if errors:
            context = {"user": user, "note": {**note, "title": title, "body": body}}
            context["errors"] = errors
            return templates.TemplateResponse(request, "note.html", context, status_code=400)
        store.update_note(conn, user["id"], note_id, title, body)
        return RedirectResponse("/", status_code=303)

    @app.get("/api/me")
    def api_me(user: ApiUser) -> dict[str, str]:
        return {"email": user["email"], "name": user["name"]}

    @app.get("/api/notes")
    def api_list_notes(conn: Conn, user: ApiUser) -> list[NoteOut]:
        return [NoteOut(**n) for n in store.list_notes(conn, user["id"])]

    @app.post("/api/notes", status_code=201)
    def api_create_note(note: NoteIn, conn: Conn, user: ApiUser) -> NoteOut:
        return NoteOut(**store.create_note(conn, user["id"], note.title, note.body))

    @app.get("/api/notes/{note_id}")
    def api_get_note(note_id: int, conn: Conn, user: ApiUser) -> NoteOut:
        note = store.get_note(conn, user["id"], note_id)
        if note is None:
            raise HTTPException(status_code=404, detail="note not found")
        return NoteOut(**note)

    @app.put("/api/notes/{note_id}")
    def api_update_note(note_id: int, note: NoteIn, conn: Conn, user: ApiUser) -> NoteOut:
        updated = store.update_note(conn, user["id"], note_id, note.title, note.body)
        if updated is None:
            raise HTTPException(status_code=404, detail="note not found")
        return NoteOut(**updated)
