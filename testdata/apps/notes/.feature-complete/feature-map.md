# Notes Feature Map

The notes app lets each signed-in person keep private notes: a title and a
body. They list, add and edit them on web pages, and do the same through a
JSON API. The feature-complete agent reads this map before it drives the
app. It describes the app on `main`; a change's own features come from its
description and diff.

## Baseline Preconditions

- The app is healthy at `http://app:8000`, with its Postgres database, and
  was started by this run. The database starts empty, then the seed step
  adds the users and their notes.
- Test users from the manifest: `alice` (`alice@fc.test`, shown as `Alice`)
  and `bob` (`bob@fc.test`, shown as `Bob`). Each sees only their own notes.
- Alice's seeded notes, by number, title and body:
  1. `Groceries`: "Milk, eggs, sourdough bread and coffee beans."
  2. `Weekend trip`: "Book the train to Melbourne and pack the rain jacket."
  3. `Team meeting`: "Agenda: budget review, hiring plan and the Q3 roadmap."
  4. `Reading list`: "Piranesi, The Overstory and Dune."
- Bob's one seeded note is number 5, `Garden`: "Plant tomatoes and basil
  once the frost has passed."
- Every criterion in a run shares the one database, so notes an earlier
  criterion added or edited are still there.

## Driving Conventions

- Every page but `/login`, and every `/api/` route, needs a signed-in user.
  Give the criterion the role whose notes it is about. The browser starts
  signed in as that role, and the `http` tool sends that role's session
  cookie with every call.
- Without a session, a page redirects to `/login` (303) and an API call
  answers 401 with `{"detail": "not signed in"}`.
- Find elements by ARIA role and accessible name. Form fields are labelled:
  `Title` and `Note` on both forms.
- The API takes and answers JSON. Send `Content-Type: application/json`.
- Give each note you add a title no other criterion uses, such as
  `Packing ac-4`, and find it by that title. Never assume a new note's
  number.
- To see another user's note, use the other role: as `bob`, Alice's note 1
  is someone else's note.
- Browser actions go through the `browser` tool, API calls through the
  `http` tool.

## Proof and Skip Reporting

- UI proof: a snapshot of the page after the action, with the note's title
  in it.
- API proof: the recorded exchange, with its status and body.
- A change to a note needs a second, read-only view of it, such as the My
  notes page or `GET /api/notes/{id}`.
- When a Given cannot be set up through the routes in this map, propose
  `unverified` and say which step failed. Never invent a route.

## Routes at a Glance

| Route | What it does |
|---|---|
| `GET /` | My notes: the new note form and the list. |
| `POST /notes` | Adds a note from the form. |
| `GET /notes/{id}` | Edit note page for one of your notes. |
| `POST /notes/{id}` | Saves the edit form. |
| `GET /api/me` | `{"email": ..., "name": ...}` of the signed-in user. |
| `GET /api/notes` | Your notes as JSON. |
| `POST /api/notes` | Adds a note. |
| `GET /api/notes/{id}` | One of your notes. |
| `PUT /api/notes/{id}` | Replaces a note's title and body. |
| `GET /login`, `POST /login` | The sign-in form and its submit. |
| `POST /logout` | Signs out. |
| `GET /health` | `{"status": "ok"}` once the database answers. |

There is no delete, on a page or in the API.

## My Notes

The `My notes` page has a `New note` form at the top, then the signed-in
user's notes, most recently changed first. Each note shows its title, as a
link to edit it, and its body. With no notes it says `No notes yet.`

### Sub-features

- `notes-list` lists only your own notes, most recently changed first.
- `notes-empty` says `No notes yet.` when you have none.
- `notes-create` adds a note from a title and an optional body, then shows
  the list with the new note at the top.
- `notes-create-invalid` shows `A note needs a title.` for an empty title,
  with status 400, and adds nothing.

### How to Get to It (User POV)

- Sign in, or choose `Notes` or `My notes` in the header.
- Go to `/` directly.
- The `Add note` button posts the form to `POST /notes`.
- API: `GET /api/notes` answers a JSON array of
  `{"id", "title", "body", "created_at", "updated_at"}`, in the page's order.
- API: `POST /api/notes` with `{"title": "...", "body": "..."}` answers 201
  with the new note.

### Driving It with feature-complete

Preconditions:

- Signed in as `alice` (four seeded notes) or `bob` (one).

- **Open the list.** Open `/`. The heading reads `My notes`. As `alice`, the
  list starts `Reading list`, `Team meeting`, `Weekend trip`, `Groceries`,
  unless an earlier criterion changed one.
- **Add a note.** Fill `Title` with a title only this criterion uses, fill
  `Note`, and choose `Add note`. The page reloads at `/` with that note
  first.
- **Add over HTTP.** Call `POST /api/notes` with `{"title": "Packing ac-4",
  "body": "Tent and stove"}`. The answer is 201 with the note and its `id`.
  `GET /api/notes` then lists it first.
- **Empty title.** Choose `Add note` with `Title` blank and the browser
  stops the submit, because the field is required. To see the app's own
  check, call `POST /notes` with a form body `title=&body=x`; the answer is
  400 and the page shows `A note needs a title.`

### Gotchas

- The list is ordered by when each note last changed, not when it was made,
  so editing a note moves it to the top.
- A title is trimmed and must be 1 to 200 characters; a body is at most
  10,000. Over the API a title that breaks this answers 422 with FastAPI's
  `detail` list, not 400.
- Adding a note is not replay-safe: each post adds another one.

## Edit a Note

The `Edit note` page shows one of your notes in a form with `Title` and
`Note` fields and a `Save` button, and a `Back to my notes` link. Saving
goes back to My notes, with the note at the top.

### Sub-features

- `note-edit` saves a new title and body.
- `note-edit-invalid` shows `A note needs a title.` for an empty title,
  with status 400, and keeps the note as it was.
- `note-not-yours` answers 404 for another user's note, or one that does not
  exist.
- `note-api-get` and `note-api-update` read and replace a note as JSON.

### How to Get to It (User POV)

- On My notes, choose a note's title.
- Go to `/notes/{id}` directly, such as `/notes/1`.
- The `Save` button posts to `POST /notes/{id}`.
- API: `GET /api/notes/{id}` answers the note.
- API: `PUT /api/notes/{id}` with `{"title": "...", "body": "..."}`
  replaces both and answers the note.

### Driving It with feature-complete

Preconditions:

- Signed in as the note's owner: `alice` for notes 1 to 4, `bob` for note 5.

- **Edit in the browser.** Open `/notes/2`, fill `Note` with new text and
  choose `Save`. My notes shows `Weekend trip` first, with the new text.
- **Edit over HTTP.** Call `PUT /api/notes/2` with both `title` and `body`.
  The answer is 200 with the new values and a later `updated_at`.
- **Someone else's note.** As `bob`, open `/notes/1` or call
  `GET /api/notes/1`. Both answer 404 with `{"detail": "note not found"}`.

### Gotchas

- `PUT` replaces the whole note: leave out `body` and it becomes empty.
  There is no `PATCH`.
- An id that is not a number answers 422, not 404.
- Edits are not undone between criteria. Edit a note you added, or one no
  other criterion is about, so later criteria still see the seeded text.

## Sign In and Out

The `Sign in` page has `Email` and `Password` fields and a `Sign in` button.
The header of every other page shows the user's name and a `Sign out`
button.

### Sub-features

- `sign-in` signs a test user in and goes to `/`.
- `sign-in-wrong` shows `Wrong email or password.` with status 401.
- `sign-out` ends the session and goes to `/login`.
- `api-me` answers the signed-in user's email and name.

### How to Get to It (User POV)

- Go to `/login` directly; a signed-in user is sent on to `/`.
- Choose `Sign out` in the header, which posts to `POST /logout`.
- API: `GET /api/me` answers `{"email": "alice@fc.test", "name": "Alice"}`.

### Driving It with feature-complete

Preconditions:

- A criterion with a role starts signed in as that role.

- **Who is signed in.** Call `GET /api/me`. The body names the role's user.
- **Wrong password.** In a criterion with no role, open `/login`, fill
  `Email` with `alice@fc.test` and `Password` with `wrong`, and choose
  `Sign in`. The page shows `Wrong email or password.`

### Gotchas

- **Never choose `Sign out` in a criterion with a role.** It ends the
  role's session on the server, which every later criterion for that role
  shares, so their pages go to `/login` and their API calls answer 401.
- The test users' passwords are not in this map and must not be guessed.
