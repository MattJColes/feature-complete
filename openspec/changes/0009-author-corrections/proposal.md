## Why

Issue #302 needs proof that a correction of criterion 2 ran only criterion 2.
Today GitHub dispatches a pull request number and a head SHA. The run key
identifies one run per head. A result alone cannot establish that the base,
description, manifest or other inputs still match. The runner has no
consumer for request.rerun and no trusted source of earlier evidence.

## What Changes

1. Handle syntax on created GitHub comments from writers on open pull
   requests. Check the complete numbered list. Reply without quoting it.
   Until the checks below exist, say that corrections are unavailable.
   Never substitute a full verification, including on a fork.
2. **BREAKING** In a new contract major after 0008, require a correction
   receipt for selective replay. Require matching host, runner, post job
   and workflow versions. Reject requests for selective replay without
   the receipt, including attempts against older artifacts.
3. Introduce a trusted source of prior evidence. The default-branch post
   job must publish a validated result, index, redacted files and a digest
   of independently resolved inputs. Authorise the source from the forge
   workflow identity and run ID. Ignore comments, PR caches and artifact
   names as provenance. Respect existing private retention and expiry.
4. The privileged host fetches and rechecks that bundle without running PR
   code. Recheck write access and the open PR. Bind the comment ID and
   original text digest to the approved head, base, inputs and bundle.
   Refuse an edited or deleted comment, missing proof, a moved head or
   changed inputs. Dispatch only a receipt reference to trusted workflow
   code. Keep raw comments, forge tokens and old evidence out of the app.
5. Compare by criterion number and content. Preserve unchanged criteria
   exactly. Reject omissions and renumbering. Mark edited and added items
   edited_by_author. Preserve route, role and risk for existing entries.
   New entries need a supported surface and use medium risk. Derive fresh
   outcome checks for edits. Treat the list as untrusted intent and redact
   it before model use or publication.

## Impact

Key resumable work by the approved receipt, including the prior bundle
digest. Atomically deduplicate deliveries and reject a stale parent.
For unchanged items retain their original windows, evidence and costs as
prior history. Isolate new evidence IDs and paths. Recheck the combined
index, rerun affected sweep and audit work and recompute all findings,
statuses and the verdict on both sides of the boundary. Verify that only
selected attempts changed before updating the sticky report. Recheck the
head immediately before publishing. A correction cannot imply fork opt-in.

Roll out the host, runner and workflows together. A rollback restores the
original pair and its saved results. Never resume a corrected run on the
old pair. Keep delivery unavailable until an approved source, the new
contract, cancellation, duplicate delivery and parity tests all pass.

## Proposed receipt and migration

The host-only comparison on contract 5 is a rehearsal. It cannot issue a
receipt. Do not upgrade saved results in place. Start with a fresh full
run on the matching contract 6 pair. Keep the old report readable on its
original pair. A missing or unsupported version requires a new full run
with the writer's consent.

At intake, trusted code records the repository ID, pull request number,
base tip, merge base, head, effective input digest, tool versions and
rules version before verification. Check that record again at post time.
A later lookup cannot establish what the earlier run saw. Only a trusted
default-branch post job can publish the parent. Locate the immutable
artifact by ID and verify its workflow ID, path, repository, SHA, run,
attempt and expiry against GitHub. A reusable post step in a verification
run cannot serve as this source.

Bind the exact result and evidence index by hashing their two binary
SHA-256 sums in that order. Validate the size and SHA-256 of every file
against the index before use. Bind the parent and intake records to the
created comment ID, writer ID, original text digest, complete corrected
list and selected numbers. Pass a reference to the trusted workflow.
Keep the original comment out of the receipt.

Reserve a parent atomically before dispatch. Keep the comment identity
and attempt with the reservation. A retry of that delivery reads its
recorded state even after the parent advances. A different comment on
the same parent cannot replace an active reservation. Recheck the current
parent and live inputs before publication. On cancellation or refusal
preserve the published pointer and report. Reconcile an interrupted
publication against the receipt before retrying it. An Actions concurrency
group alone cannot provide this record.

For each retained criterion the post job checks its identity, expectation,
standing window, proposal and cited evidence against the validated parent.
Carry forward the original source run, bounds and expiry for that row.
Only this authenticated match permits a window before the child started.
New attempts must lie inside the child run. Recompute statuses from proof
and account for new usage separately. Never extend an earlier expiry by
copying the files into a new report.

## Trial limits

The opt-in workflow serialises each PR, checks successful run history
and claims a comment with a GitHub reaction. It rejects repeated delivery
and workflow reruns. The same post job can reconcile
an interrupted summary against the exact completed check and receipt.
A cancelled job stays cancelled. Keep the trial disabled until the live
edit and recovery have been qualified. The synthetic rehearsal cannot authorise a correction.
