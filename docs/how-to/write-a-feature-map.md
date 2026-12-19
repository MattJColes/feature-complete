---
description: Draft a Feature Map with fcx map init, fill in where each feature lives and how to drive it, and check it with fcx map lint.
---

# Write a Feature Map

**Goal.** At the end your repository has a
[Feature Map](../reference/glossary.md#feature-map) at
`.feature-complete/feature-map.md` on its main branch, and `fcx map lint`
passes. The map is a Markdown file that tells the agent where each feature
lives, how to reach it and what traps to avoid. With a good map, runs waste
fewer turns finding their way around your app.

A map is optional. Without one, a run carries on and warns:

```text
Warning (feature_map_missing): There is no Feature Map at .feature-complete/feature-map.md, so the run had no routes, roles or gotchas to go on. Draft one with fcx map init.
```

## What the Map Is For

The map is used twice in a run:

- When the model writes the [criteria](../reference/glossary.md#criterion),
  it reads the map to name the right routes and roles.
- When the agent tries a criterion, it gets the map's opening sections and
  each feature entry that matches the criterion.

An entry matches a criterion in two ways:

- A path in its `How to Get to It (User POV)` section matches the
  criterion's route. Put each path in backticks. A method before it, such
  as `GET /api/invoices`, and a query after it are ignored. A `:id` or
  `{id}` segment matches any one segment.
- The criterion names one of its sub-feature IDs, such as `invoice-void`.

When nothing matches, the agent gets only the titles of your features.

## Before You Start

- A [manifest](../reference/glossary.md#manifest) committed on your main
  branch, and `fcx doctor` passing. See [Write a manifest](write-a-manifest.md).
- Test users in the manifest's `auth` block, if your app has a login. The
  draft crawls the app as each of them.
- The [example map](https://github.com/MattJColes/feature-complete/blob/main/examples/feature-map.md)
  open beside you. It maps a made-up invoices app called Ledgerly.

## Steps

1. **Draft it with fcx map init.** Run it at the repository root:

    ```bash
    fcx map init
    ```

    It boots your committed app in the [sandbox](../reference/glossary.md#sandbox),
    logs in as each role and follows links within the app. It needs no
    model. On a copy of the sample invoices app with its finished map taken
    out, it prints:

    ```text
    fcx: booting c8f51e5c8cd4 and crawling it as each role; fc-runner's log is in .fc/map/c8f51e5c8cd4-e3b0c44298fc1c14/runner.log
    Drafted 2 feature entries in .feature-complete/feature-map.md. Edit every TODO, then run fcx map lint.
    ```

    The crawl only opens pages. It never clicks a button or submits a form,
    even one labelled `Delete`, and the browser refuses any request other
    than GET or HEAD. Each form it finds lands in the draft, and each one
    that changes data becomes a gotcha.

    Pages with only their IDs different, such as `/invoices/7` and
    `/invoices/8`, become one entry for `/invoices/:id`. It skips the login
    page and sign-out links. `--max-pages` caps the pages it opens for each
    role; it defaults to 50, a default to tune. It will not replace an
    existing map without `--force`.

2. **Fill in each TODO.** The draft has the whole structure, with `TODO`
   wherever the crawl could not tell. Here is one entry from the invoices
   app's draft:

    ```markdown
    ## Team

    TODO: one paragraph on what the user sees here.

    ### Sub-features

    - `settings-team`: TODO: say what it does.

    ### How to Get to It (User POV)

    - Go to `/settings/team` directly.
    - Choose `Team` on the Invoices page.

    ### Driving It with feature-complete

    Preconditions:

    - Logged in as `admin` or `member`.

    - TODO: the steps, naming elements by role and accessible name. Forms here:
      `Delete` (`POST /settings/team/delete`).

    ### Gotchas

    - `Delete` (`POST /settings/team/delete`) changes data; the crawl did not submit it.
    - TODO: loading quirks, time zones and actions that are not replay-safe.
    ```

    Replace every `TODO` with what you know. Pages reached only by filling
    in a form, such as search results, are not in the draft. Add them by
    hand.

3. **Lint it.** `fcx map lint` checks the map's structure. It reads
   `.feature-complete/feature-map.md`, or the path you give it:

    ```bash
    fcx map lint
    ```

    ```text
    .feature-complete/feature-map.md: no problems.
    ```

    Each problem is one warning naming the feature, and the command exits 1:

    ```text
    warning feature_map_invalid: Feature Map entry "Invoices List": "Gotcha" is not one of the four sections; missing "Gotchas"
    .feature-complete/feature-map.md: 1 problem.
    ```

    Lint checks headings, not content, so a draft full of `TODO` still
    passes. A run gives the same `feature_map_invalid` warnings, and carries
    on.

4. **Commit it to your main branch.** Like the manifest, the map is read
   from the base branch, so a branch that edits it is verified with the
   base copy. To try your branch's copy, run `fcx verify
   --use-head-manifest`, which reads both the manifest and the map from
   your branch.

5. **Keep it current.** Add a gotcha whenever one costs a run, such as a
   slow-loading table or a time zone trap.

## The Format

The map starts with an H1 title, then three H2 sections that apply to
every feature:

- `Baseline Preconditions`: the state every recipe starts from, such as
  seed data and the test users.
- `Driving Conventions`: how to find elements and which tool to use for
  what.
- `Proof and Skip Reporting`: what evidence each kind of check needs.

Then comes one H2 per feature. Each feature has one paragraph on what the
user sees, then exactly these four H3 sections, in this order:

| Section | What goes in it |
|---|---|
| `Sub-features` | One line per sub-feature, each with an ID in backticks, such as `invoices-filter-date`. |
| `How to Get to It (User POV)` | Navigation, direct URLs and API routes, each path in backticks. |
| `Driving It with feature-complete` | Starts with `Preconditions:`, then steps that name elements by role and accessible name. |
| `Gotchas` | Loading quirks, time zones and actions that are not [replay-safe](../reference/glossary.md#replay-safe). |

An H2 with no H3 sections is a general note, not a feature, so lint lets
it pass. Keep implementation details, such as file names and class names,
out of the map: the agent drives the app as a user would. A large app can
move a feature into `.feature-complete/features/<id>.md` and link it from
the map.

## Check It Worked

- `fcx map lint` prints `no problems.` and exits 0.
- `grep TODO .feature-complete/feature-map.md` prints nothing.
- A run shows no `feature_map_missing` or `feature_map_invalid` warning.
- The criteria in a run name the routes and roles from your map.

## Related

- [Write a manifest](write-a-manifest.md)
- [Example Feature Map](https://github.com/MattJColes/feature-complete/blob/main/examples/feature-map.md)
- The demo apps' finished maps, for the
  [invoices](https://github.com/MattJColes/feature-complete/blob/main/testdata/apps/invoices/.feature-complete/feature-map.md),
  [notes](https://github.com/MattJColes/feature-complete/blob/main/testdata/apps/notes/.feature-complete/feature-map.md)
  and [shop](https://github.com/MattJColes/feature-complete/blob/main/testdata/apps/shop/.feature-complete/feature-map.md)
  apps
- [Security model](../explanation/security-model.md): the map reaches the
  model as untrusted text
- [How a run works](../explanation/how-a-run-works.md)

## Refresh the map after a merge

Check out the up-to-date default branch. Run the same read-only crawl
against the committed app and save the patch.

```sh
patch=$(mktemp)
fcx map refresh > "$patch"
```

An empty patch means the map covers the routes the crawl found. Review
a non-empty patch before you apply it.

```sh
git apply --check "$patch"
git apply "$patch"
fcx map lint
```

Fill in the new TODOs and commit the map on a review branch. The patch
adds new routes. It leaves your existing text and gotchas in place.
