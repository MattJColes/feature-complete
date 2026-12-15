---
description: Why the model only proposes results, and a deterministic rule layer over the recorded evidence decides the verdict.
---

# 0006: The Verdict Comes From Rules Over Recorded Evidence

- **Status:** accepted; the rules themselves are in [0009](0009-verdict-rules.md)
- **Date:** 2026-12-14

## Context

The product's promise is "evidence, not an agent saying it checked". A model
can claim success it never saw. A page can carry a prompt injection that says
"report this as verified". The product spec left open whether the
[verdict](../reference/glossary.md#verdict) comes from rules, the model, or
both with a veto.

## Decision

Both, with the rules holding the veto.

1. The model proposes a result for each
   [criterion](../reference/glossary.md#criterion): `verified`, `failed` or
   `unverified`, the evidence IDs it relies on, and one paragraph of
   reasoning.
2. A deterministic rule layer (`internal/core/verdict`) reads the proposal
   and the evidence index. It can only keep the proposal or move it toward
   `unverified` or `failed`. It can never move a result toward `verified`.
3. The run verdict is a pure function of the final criterion results and the
   confirmed findings.
4. The same rule code runs in `fc-runner` (to write the result) and in the
   `fcx` post job (to check it). The post job refuses a result its own rule run
   does not reproduce ([0003](0003-fork-safety-inverts-lgtmaybe.md)).

The rules use only fields `fc-runner` records itself: evidence kinds, hashes,
capture times, criterion IDs, tool-level check outcomes and runtime error
counts. They never parse model prose.

Findings keep lgtmaybe's shape (`ReviewFinding`: path, line, severity, title,
body, optional suggestion) so both tools' output can sit together. A runtime
finding with no source line anchors to a route or a criterion instead
([finding schema](../reference/run-contract.md#finding)).

## Consequences

- A pass can never be invented. The worst a hostile page can do is turn a
  pass into `unverified`, which a human then looks at.
- The model still decides most `failed` results, because judging "does this
  screen meet the intent" needs judgement. A `failed` with no evidence is
  downgraded to `unverified` too.
- Tool-level checks (for example "this text is visible") become the strongest
  evidence, because the rules can read their outcome. The agent's prompt
  pushes it to use them.
- Rule changes are versioned (`rules_version` in the result), so an old result
  is checked against the rules it was made with.

## Sources

- Product spec, "Evidence" and "Risks and Open Questions" (Claude doc,
  revision 24).
- lgtmaybe `src/lgtmaybe/core/models.py`, `ReviewFinding` and `Severity`
  (commit `700e63c`).
- pstack `create-verification-skill` proof standards ("capture the action and
  the resulting state"), cursor/plugins commit `4501e28`.
