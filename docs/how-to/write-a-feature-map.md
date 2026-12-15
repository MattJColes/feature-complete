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

1. **Draft it with fc map init.** It boots the app, logs in as each role and
   follows same-origin links breadth-first. It writes one draft entry per
   page group, with `TODO` where it could not tell. It never submits a form,
   even one labelled `Delete`. `--max-pages` defaults to 50, a default to
   tune. TODO(task-22): sample output and how long a crawl of the sample
   app takes.

    ```bash
    fc map init --output .feature-complete/feature-map.md
    ```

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

4. **Lint it.** `fc` lints the map on every run. Each break is a
   `feature_map_invalid` warning that names the feature, never a failed run.
   TODO(task-22): the command that lints the map on its own, and a sample
   warning.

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
    The attempt records the titles of the entries it was given as
    `feature_entries`. TODO(task-22): where the report shows them.

7. **Keep it current.** Add a gotcha whenever one costs a run. After merges,
   `fc map refresh` will propose updates as a pull request; it is planned for
   a later phase. TODO(phase-3): how to schedule `fc map refresh` in CI.

## Check It Worked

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
