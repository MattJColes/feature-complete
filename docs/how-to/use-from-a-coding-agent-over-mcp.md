---
description: Let a coding agent such as Claude Code verify its own changes by calling feature-complete as an MCP tool, or through fcx verify --format agent.
---

# Use from a Coding Agent over MCP

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a developer who works with a coding agent such as
Claude Code or Cursor. At the end the agent can verify the changes it made,
and read which checks passed with paths to the evidence. `fcx mcp` serves one
tool, `verify_changes`, over [MCP](../reference/glossary.md#mcp) stdio. It is
planned for a later phase. Until then, the agent can run `fcx verify` in a
shell.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- Docker running, and `fcx doctor` passing in the repo. See
  [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).
- A model credential in the environment the agent starts `fcx` from.

## Steps

1. **Know what the tool does.** `verify_changes` runs the same pipeline as
   `fcx verify` on your local changes. The app still runs only in the
   [sandbox](../reference/glossary.md#sandbox). Nothing is posted anywhere.

2. **Register the server.** Add `fcx mcp` to your agent's MCP settings, run
   from the repo you want verified. TODO(later): the `claude mcp add` line
   and a JSON config block for other clients.

3. **Ask the agent to verify.** For example: "verify my changes and fix any
   criterion that fails". TODO(later): the tool's input fields, such as base
   and working, and its output shape.

4. **Read the result.** Each line names a
   [criterion](../reference/glossary.md#criterion) or a finding, its
   result, and the paths of its evidence. The
   [verdict](../reference/glossary.md#verdict) comes from rules over that
   evidence, so the agent cannot talk its way to a pass.

5. **Until fcx mcp exists, use the agent format.** The agent can run this in
   a shell and read stdout:

    ```bash
    fcx verify --working --format agent
    ```

    It prints one line per criterion and finding, with evidence paths and no
    colour codes. The exit code follows the gate: 0 passed, 1 failed, 2 not
    runnable, 3 the tool broke.

6. **Mind the cost.** Each call is a full run, with model spend and
   minutes. The manifest's `budget` caps each run. See
   [Set budgets and triggers](set-budgets-and-triggers.md).

## Check It Worked

- The agent lists `verify_changes` among its tools.
- A call writes a run folder under `.fc/runs/`, with `report.html`.
- TODO(later): a sample agent transcript.

## Related

- [Verify before you push](verify-before-you-push.md)
- [Read a report](read-a-report.md)
- [Exit codes](../reference/exit-codes.md)
- [CLI reference](../reference/cli.md)
