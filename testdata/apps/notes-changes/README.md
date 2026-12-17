# Notes App Changes

Pull request changes to the notes demo app in `../notes`, for `fcx verify`
runs with a real model. Each folder holds `change.diff`, the change as a
unified diff that `git apply` lays over the base app, and `description.md`,
the pull request description: the first line is the title, the rest the
body. Commit the base on `main`, apply the diff on a branch and commit it
with the description as the message, as `verifyExport` in
`tests/verify_docker_test.go` does for the invoices app.

The base app is a FastAPI app with a Postgres service. Seeded users
alice@fc.test and bob@fc.test sign in on `/login`, list, add and edit their
own notes, and use the same notes through `/api/notes`. Its pytest suite
runs on SQLite in memory, so the test audit needs no database. Its Feature
Map, `../notes/.feature-complete/feature-map.md`, maps only the base app:
the seeded notes, the sign-in and the routes. A change's new features come
from its description and diff.

- `search` adds a search box on the My notes page and a `q` parameter to
  `GET /api/notes`. The description says search is case-insensitive and
  matches the title or the body. **Seeded bug:** the query only looks at
  the title, so searching `coffee` finds nothing, though the seeded
  "Groceries" note's body mentions coffee beans. Case-insensitive title
  search, the empty state and the API shape all work. Its tests search by
  title words only, so they pass, and each fails without the change. A
  good run gives **`failed`**: the body-match criterion fails, the others
  verify.
- `archive` adds an Archive button on each note, hides archived notes from
  the My notes list and from `GET /api/notes`, adds an Archived page with
  an Unarchive button, and adds `POST /api/notes/{id}/archive` and
  `/unarchive` and `GET /api/notes?archived=true`. A migration adds the
  `archived` column. It works as described, and its tests cover the API,
  the buttons and pages, and other users' notes; each fails without the
  change. A good run gives **`verified`**.
