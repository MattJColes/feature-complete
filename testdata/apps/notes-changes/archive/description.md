Let people archive notes they are done with

Adds archiving, so a note you no longer need is out of the way without
being deleted.

- Each note on the My notes page has an Archive button. Archiving a note
  takes it off the My notes list and back to that page.
- A new Archived page, linked from the header, lists your archived notes,
  most recently changed first. Each has an Unarchive button that puts the
  note back on the My notes list. With nothing archived, the page says
  "No archived notes."
- Archiving keeps the note's title and body as they were. An archived note
  can still be opened and edited at `/notes/{id}`.
- `POST /api/notes/{id}/archive` and `POST /api/notes/{id}/unarchive`
  archive and unarchive a note and answer it as JSON. Every note in the
  API now has an `archived` field, `false` for a new note.
- `GET /api/notes` leaves archived notes out. `GET /api/notes?archived=true`
  lists only the archived ones.
- You can only archive or unarchive your own notes: anyone else gets a
  404, and so does a note that does not exist.

The database gets an `archived` column through a new migration,
`0002_add_archived`. Existing notes start unarchived.

How to see it: sign in as alice@fc.test and press Archive on "Groceries".
It leaves My notes and shows on the Archived page. Press Unarchive there
and it is back on My notes. Through the API, `POST /api/notes/1/archive`
answers the note with `"archived": true`, and it is then missing from
`GET /api/notes` and listed by `GET /api/notes?archived=true`.

Tests: `tests/test_archive.py` covers the API, the buttons and pages,
and other users' notes.
