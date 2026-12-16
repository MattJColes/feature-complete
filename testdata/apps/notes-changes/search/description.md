Add search to the notes list

Adds a search box above the notes on the My notes page, and a `q`
parameter to `GET /api/notes`, so people can find a note without
scrolling through all of them.

How search works:

- A note matches when the search text appears anywhere in its title or
  its body.
- Search is case-insensitive: `trip`, `Trip` and `TRIP` find the same
  notes.
- `%` and `_` are matched as plain characters, not as wildcards.
- An empty search shows every note, as before.
- Search only ever looks at the signed-in user's own notes.

On the page, the box keeps what you typed, a line says how many notes
match, and a "Clear search" link goes back to the full list. When nothing
matches, the page says "No notes match your search."

`GET /api/notes?q=...` answers the matching notes in the same shape and
order as the full list (most recently changed first). Without `q`, it
answers every note.

How to see it: sign in as alice@fc.test. Search for `trip` or `TRIP` and
only "Weekend trip" is listed. Search for `coffee` and only "Groceries" is
listed, because its body mentions coffee beans. The same queries work on
`GET /api/notes?q=trip` and `GET /api/notes?q=coffee`.

Tests: `tests/test_search.py` covers matching, case, wildcards, other
users' notes and the page.
