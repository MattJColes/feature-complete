# Ledgerly Feature Map

This file is the maintained index of Ledgerly's user-facing features. The
feature-complete agent reads it before it drives the app, and uses the
matching feature entry as its recipe. Keep it at
`.feature-complete/feature-map.md`. In CI it is read from the base branch.

`fcx map init` drafts it by crawling the running app, and `fcx map lint`
checks it against the entry contract below. Edit it by hand whenever a
gotcha costs a run.

## Baseline Preconditions

- The app is healthy at `http://app:3000` and was started by this run.
- The seed profile `fc` is loaded: accounts `Acme` and `Globex`, 24 invoices
  for `Acme` dated January to June 2026, 3 for `Globex`.
- Test users from the manifest: `admin` (sees every account) and `member`
  (belongs to `Acme` only).
- No feature flags are set beyond the seed defaults.

## Driving Conventions

- Start every recipe from the baseline state unless its preconditions say
  otherwise.
- Find elements by ARIA role and accessible name, never by CSS class or
  position.
- Browser actions go through the `browser` tool, API calls through the `http`
  tool, commands through the `shell` tool.
- Log in through `/login` as the role the criterion names. Never reuse a
  session across roles.
- Undo any data you change, but keep the evidence.

## Proof and Skip Reporting

- Capture the action and the resulting state, not only the final screen.
- UI proof: a photo after the last action, with the account name visible, and
  the attempt's video or trace.
- API proof: the request and response in the network log, with status and
  body.
- A change to stored data needs a second, read-only view of it.
- Name the feature ID and entry point with every piece of evidence.
- An entry point you could not reach is reported as unreached, with the
  precondition that failed. Never verify it through a different path.

## Feature Entry Contract

Each feature is an H2 with one paragraph on what the user sees, then exactly
four H3 sections in this order: `Sub-features`, `How to Get to It (User
POV)`, `Driving It with feature-complete` (starting with `Preconditions:`),
and `Gotchas`. Keep implementation details out. A large app can move a
feature into `.feature-complete/features/<id>.md` and link it from here.

## Invoices List

Members see their account's invoices, filter them by date and status, and
open one to see its lines. Admins see every account's invoices and can
filter by account.

### Sub-features

- `invoices-list` shows the account's invoices, newest first, 20 per page.
- `invoices-filter-date` limits the list to a date range.
- `invoices-filter-account` (admin only) limits the list to one account.
- `invoices-empty` shows "No invoices yet" when nothing matches.

### How to Get to It (User POV)

- Choose `Invoices` in the left navigation.
- Go to `/invoices` directly.
- API: `GET /api/invoices?from=&to=&account_id=`.

### Driving It with feature-complete

Preconditions:

- Logged in as `member` or `admin`.

- **Open the list.** Choose the `Invoices` link. The heading reads
  `Invoices` and a table named `Invoices` has 20 rows.
- **Filter by date.** Fill `From` with `2026-03-01` and `To` with
  `2026-03-31`, then choose `Apply`. Every row's `Issued` cell is in March
  2026.
- **Empty state.** Filter `From` `2030-01-01`. The text `No invoices yet`
  appears and the table is gone.

### Gotchas

- The table loads after a skeleton; wait for the `Invoices` table, not the
  heading.
- Dates display in the account's time zone (`Australia/Sydney` for `Acme`).
  Compare dates, not timestamps.
- The empty state needs a filter: the seed always has invoices.

## Export Invoices as CSV

Members download the invoices they can see as a CSV file, respecting the
active filters.

### Sub-features

- `export-csv` downloads `invoices.csv` with a header row.
- `export-respects-filters` exports only the filtered rows.

### How to Get to It (User POV)

- Choose `Export CSV` above the invoices table.
- API: `GET /api/invoices/export?from=&to=&account_id=` returns `text/csv`.

### Driving It with feature-complete

Preconditions:

- Logged in as `member`.
- On `/invoices`.

- **Export.** Choose `Export CSV`. A status reads `Exported 24 invoices to
  invoices.csv`.
- **Export filtered.** Apply a March 2026 date filter, then choose `Export
  CSV`. The status reads `Exported 4 invoices to invoices.csv`.
- **File contents.** Call `GET /api/invoices/export?from=2026-03-01&to=2026-03-31`.
  The response is `text/csv` with a header and only March rows.
- **Cross-account check.** As `member`, call
  `GET /api/invoices/export?account_id=<Globex id>`. The response is 403.

### Gotchas

- The download is a `blob:` URL the browser tool cannot open. Check the
  file's rows through the API with the `http` tool.
- The button is disabled while the table loads.

## Team Invites

Admins invite a new member by email. The invite appears as pending until
accepted.

### Sub-features

- `invite-send` sends an invite and lists it as `Pending`.
- `invite-revoke` revokes a pending invite.

### How to Get to It (User POV)

- Choose `Settings`, then `Team`, then `Invite member`.
- API: `POST /api/invites` with `{"email": "..."}`.
- API: `DELETE /api/invites/<id>` revokes one.

### Driving It with feature-complete

Preconditions:

- Logged in as `admin`.
- No invite exists for `new.person@fc.test`.

- **Send.** Choose `Invite member`, fill `Email` with `new.person@fc.test`,
  choose `Send invite`. A status reads `Invite sent` and the `Pending
  invites` list has `new.person@fc.test`.
- **Revoke.** Call `DELETE /api/invites/<id>` for that invite. The response
  is 204, and after a reload the `Pending invites` list no longer has it.

### Gotchas

- Sending an invite is not replay-safe: it sends an email. Check `Pending
  invites` before sending again.
- The `Revoke` button opens a native `confirm()`. The browser tool dismisses
  every dialog, so revoke through the API instead.
