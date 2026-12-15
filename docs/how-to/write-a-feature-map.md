---
description: Write and maintain the Feature Map that tells the feature-complete agent where each feature lives, how to drive it and what traps to avoid.
---

# Write a Feature Map

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer whose runs waste turns finding
their way around the app. At the end the repo has a
[Feature Map](../reference/glossary.md#feature-map) at
`.feature-complete/feature-map.md` on its default branch. It lints clean,
and the agent uses its entries as recipes. A map is optional: without one a
run carries on and warns `feature_map_missing`.

## Before You Start

- A working [manifest](../reference/glossary.md#manifest). See
  [Write a manifest](write-a-manifest.md).
- The roles and seed data your manifest's `setup` creates.
- The [example map](https://github.com/MattJColes/feature-complete/blob/main/examples/feature-map.md)
  open beside you. It maps a stand-in invoices app called Ledgerly.

## Steps

1. **Draft it with fcx map init.** It boots the app, logs in as each role and
   follows same-origin links breadth-first. A page group is a path with its
   IDs replaced, so `/invoices/7` and `/invoices/8` are one group,
   `/invoices/:id`. It writes one draft entry per page group, with `TODO`
   where it could not tell. It skips the login page, sign-out links and
   file downloads. `--max-pages` caps the pages opened for each role. It
   defaults to 50, a default to tune.

    ```bash
    fcx map init --output .feature-complete/feature-map.md
    ```

    The crawl only opens pages. It never clicks, fills or submits a form,
    even one labelled `Delete`. The browser also refuses any request other
    than GET or HEAD, so a page's own script cannot post either. Each form
    lands in the draft, and each one that changes data becomes a gotcha.
    It needs no model. On the test app, the crawl after boot takes about
    six seconds and prints:

    ```text
    Drafted 2 feature entries in .feature-complete/feature-map.md. Edit every TODO, then run fcx map lint.
    ```

    Part of that draft:

    ```markdown
    ## Team

    TODO: one paragraph on what the user sees here.

    ### Sub-features

    - `settings-team`: TODO: say what it does.

    ### How to Get to It (User POV)

    - Go to `/settings/team` directly.
    - Choose `Team` on the Invoices page.
    ```

    The draft gives every page group the four sections. Replace each `TODO`
    with what you know. Pages only reached by filling a form, such as a
    search result, are not in the draft. Add them by hand.

2. **Write the three opening sections.** After the H1, add
   `Baseline Preconditions` (the state every recipe starts from),
   `Driving Conventions` (how to find elements, which tool for what) and
   `Proof and Skip Reporting` (what evidence each kind of check needs).
   Copy them from the example and change the facts.

3. **Write one entry per feature.** Each feature is an H2 with one paragraph
   on what the user sees. Then come exactly four H3 sections, in this order:

    - `Sub-features`: one line per sub-feature, each with an ID such as
      `invoices-filter-date`.
    - `How to Get to It (User POV)`: navigation, direct URLs and API routes.
    - `Driving It with feature-complete`: starts with `Preconditions:`, then
      steps that name elements by role and accessible name.
    - `Gotchas`: loading quirks, time zones, actions that are not
      [replay-safe](../reference/glossary.md#replay-safe).

    Keep implementation details out. A large app can move a feature into
    `.feature-complete/features/<id>.md` and link it from the map.

4. **Lint it.** `fcx` lints the map on every run. Each break is a
   `feature_map_invalid` warning that names the feature, never a failed run.
   To check the map on its own, run `fcx map lint`. It reads
   `.feature-complete/feature-map.md`, or the path you give it. It prints
   one warning per feature that breaks the contract and exits 1, so CI can
   run it:

    ```text
    warning feature_map_invalid: Feature Map entry "Invoices List": missing "Gotchas"
    .feature-complete/feature-map.md: 1 problem.
    ```

    A clean map prints `no problems.` and exits 0. An H2 with no H3 is a
    general section, not a feature, so notes like `Feature Entry Contract`
    in the example pass.

5. **Merge it to the default branch.** The map is read from the base branch,
   like the manifest. A pull request that edits it runs with the base copy
   and warns `config_changed`
   ([ADR 0004](../decisions/0004-manifest-and-feature-map-from-base.md)).

6. **Check the agent uses it.** The intent stage uses the map to name routes
   and roles in each [criterion](../reference/glossary.md#criterion). Then,
   for each criterion, the agent gets the map's opening and its general
   sections, plus each feature entry that matches. An entry matches in two
   ways:

    - A path in its `How to Get to It (User POV)` section matches the
      criterion's route. Put each path in backticks. A method before it,
      such as `GET /api/invoices`, and a query after it are ignored. A
      `:id` or `{id}` segment matches any one segment.
    - The criterion names one of its sub-feature IDs, such as
      `invoice-void`.

    When nothing matches, the agent gets only the titles of your features.
    Each attempt's `attempt_finished` event lists the titles of the entries
    it was given as `feature_entries`. See the
    [run contract](../reference/run-contract.md).

7. **Keep it current.** Add a gotcha whenever one costs a run. After merges,
   `fcx map refresh` will propose updates as a pull request; it is planned for
   a later phase. TODO(phase-3): how to schedule `fcx map refresh` in CI.

## Check It Worked

- `fcx map lint` prints `no problems.`
- A run reports no `feature_map_missing` or `feature_map_invalid` warning.
- Criteria name the routes and roles from your map.
- Each criterion's attempt lists the entry you expect in `feature_entries`.
  If it is empty, check that the entry names the criterion's route in
  backticks.

## Related

- [Feature map spec](https://github.com/MattJColes/feature-complete/blob/main/openspec/specs/feature-map/spec.md)
- [Write a manifest](write-a-manifest.md)
- [Security model](../explanation/security-model.md): the map reaches the
  model as untrusted text, inside its own marker family
- [How a run works](../explanation/how-a-run-works.md)
