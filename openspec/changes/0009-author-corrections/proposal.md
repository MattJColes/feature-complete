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
