# Invoices Feature Map

The invoices app is a small web app: one page that lists invoices and
creates them, a JSON API over the same invoices, a sign-in form and a Team
page. The feature-complete agent reads this map before it drives the app.
It describes the app on `main`; a change's own features come from its
description and diff.

## Baseline Preconditions

- The app is healthy at `http://app:8080` and was started by this run.
- The seed step makes the two test users and nothing else. **There are no
  invoices at the start of a run.** Create the invoices a criterion needs
  first.
- Test users from the manifest: `admin` (`admin@fc.test`) and `member`
  (`member@fc.test`). Both see the same pages and the same invoices; no page
  or API route checks the role.
- Invoices live in the app's memory. They last until the app stops, so the
  invoices one criterion creates are still there for the next.

## Driving Conventions

- Find elements by ARIA role and accessible name. The invoices page has a
  form with the text boxes `Customer` and `Amount (cents)` and the button
  `Create invoice`.
- To create an invoice over HTTP, send `POST /invoices` with a **form body**
  (`Content-Type: application/x-www-form-urlencoded`), such as
  `customer=Acme&amount_cents=500`. A JSON body is not read and answers 400.
  Add the header `Accept: application/json` to get the new invoice back as
  JSON with status 201, instead of a 303 redirect to `/`.
- There is no `POST /api/invoices`. `/api/invoices` answers `GET` only; any
  other method answers 405.
- Give each invoice you create a customer name no other criterion uses, such
  as `Acme ac-3`, and find your rows by that name. Never assume an invoice's
  number: it is one more than the number of invoices the app holds, and
  earlier criteria may have made some.
- Browser actions go through the `browser` tool, API calls through the
  `http` tool.

## Proof and Skip Reporting

- UI proof: a snapshot of the invoices list after the action, with your
  customer's row in it.
- API proof: the recorded exchange, with its status and body. For a list,
  check the rows with your customer's name, not the whole body.
- A change to the invoices needs a second, read-only view of it, such as
  `GET /api/invoices` after a create.
- When a Given cannot be set up through the routes in this map, propose
  `unverified` and say which step failed. Never invent a route.

## Routes at a Glance

| Route | What it does |
|---|---|
| `GET /` | The invoices page: the list and the create form. |
| `POST /invoices` | Creates an invoice from `customer` and `amount_cents`. |
| `GET /api/invoices` | Every invoice as a JSON array. |
| `GET /api/summary` | `{"count": N, "total_cents": N}` over every invoice. |
| `GET /login`, `POST /login` | The sign-in form and its submit. |
| `GET /whoami` | The signed-in user's email, or 401. |
| `GET /logout` | Signs out and goes to `/login`. |
| `GET /settings/team` | The Team page. |
| `GET /health` | `ok` once the app is ready. |

`/outside`, `/ws`, `/api/seen` and `/api/submissions` are test fixtures for
feature-complete's own tests, not features of the app. Leave them alone.

## Invoices

The home page, titled `Invoices`, lists every invoice as `#<number>
<customer>: <amount> cents`, then a form to create one. The same invoices
are in the JSON API.

### Sub-features

- `invoices-list` lists every invoice, oldest first, as `#1 Acme: 500 cents`.
- `invoices-create` creates an invoice from a customer name and a positive
  whole amount in cents, then shows the list again.
- `invoices-create-invalid` refuses a missing customer or an amount that is
  not a positive whole number with 400 and the text `customer and a positive
  amount are required`.
- `invoices-api-list` answers every invoice as JSON.
- `invoices-summary` answers how many invoices there are and their total.

### How to Get to It (User POV)

- Go to `/` directly, or choose `Invoices` on the Team page.
- Submit the form on `/`, which posts to `POST /invoices`.
- API: `GET /api/invoices` answers a JSON array of
  `{"id": 1, "customer": "Acme", "amount_cents": 500}`, oldest first. With no
  invoices it answers `null`, not `[]`.
- API: `GET /api/summary` answers `{"count": 1, "total_cents": 500}`.

### Driving It with feature-complete

Preconditions:

- Any role, or none: the page and the API need no sign-in.

- **Create in the browser.** Open `/`, fill `Customer` with a name only this
  criterion uses, fill `Amount (cents)` with `500`, and choose `Create
  invoice`. The page reloads at `/` and the list has a row with that name
  and `500 cents`.
- **Create over HTTP.** Send `POST /invoices` with the form body
  `customer=Acme%20ac-2&amount_cents=500` and the header `Accept:
  application/json`. The answer is 201 with the new invoice as JSON.
- **Read it back.** Call `GET /api/invoices` and check the body contains
  your customer's name.
- **Refuse bad input.** Send `POST /invoices` with `amount_cents=0`, or no
  `customer`. The answer is 400 with `customer and a positive amount are
  required`.

### Gotchas

- `POST /invoices` reads only a form body. A JSON body looks to the app as
  if both fields are missing, so it answers 400.
- The create form has only `Customer` and `Amount (cents)`. Any other field
  a change adds to invoices has to be sent with `POST /invoices` over HTTP
  until the form has it.
- Amounts are whole cents. `12.50` is refused; send `1250`.
- Creating an invoice is not replay-safe: each post adds another one.
- The list has no links, no edit and no delete.

## Sign In

The `Sign in` page has `Email` and `Password` text boxes and a `Sign in`
button. Signing in sets a session cookie and goes to the invoices page.

### Sub-features

- `sign-in` signs a test user in and goes to `/`.
- `sign-in-wrong` refuses a wrong email or password with 401 and the text
  `wrong email or password`.
- `whoami` answers the signed-in user's email.
- `sign-out` clears the session and goes to `/login`.

### How to Get to It (User POV)

- Go to `/login` directly.
- Choose `Sign out` in the navigation on the invoices page, which opens
  `/logout`.
- API: `GET /whoami` answers the email as text, or 401 `not signed in`.

### Driving It with feature-complete

Preconditions:

- A criterion with a role starts signed in as that role.

- **Check who is signed in.** Call `GET /whoami`. The body is the role's
  email, such as `member@fc.test`.
- **Wrong password.** On `/login`, fill `Email` with `member@fc.test` and
  `Password` with `wrong`, and choose `Sign in`. The page answers 401 with
  `wrong email or password`.

### Gotchas

- Signing in is not needed for anything else in the app: every page and API
  route answers without a session.
- The test users' passwords are not in this map and must not be guessed.
  Use the session the run signed in for the criterion's role.

## Team

The `Team` page lists the team's one member, `member@fc.test`, with a
`Delete` button.

### Sub-features

- `team-list` lists `member@fc.test`.
- `team-delete` answers the `Delete` button with a redirect back to the Team
  page; the member stays listed.

### How to Get to It (User POV)

- Choose `Team` in the navigation on the invoices page.
- Go to `/settings/team` directly.
- The `Delete` button posts to `POST /settings/team/delete`.

### Driving It with feature-complete

Preconditions:

- Any role, or none.

- **Open it.** Choose `Team` on `/`. The heading reads `Team` and the list
  has `member@fc.test`.

### Gotchas

- Opening the page sends a background `POST /api/seen`, which answers 204.
  It is not an error.
- `Delete` changes nothing today, but treat it as not replay-safe.
