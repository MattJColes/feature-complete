## Host intake

- [x] Reproduce ignored edits and verify the created-event and writer gate.
- [x] Validate the numbered list on an open PR. Explain rejected input without repeating it. Leave dispatch disabled.
- [x] Compare the full list against supplied trusted criteria locally. Reject omissions and renumbering. Retain unchanged criteria and select only edits and additions for fresh checks.

## Selective replay

- [x] Implement the versioned receipt and trusted prior bundle format after 0008. Test migration, expiry, stale heads, changed inputs and forged provenance.
- [x] Bind a verified comment and its digest to the exact PR, base, head, inputs, previous bundle and unique replay identity. Test races and duplicate delivery.
- [x] Preserve unchanged evidence, regenerate edited outcomes and run only edited or added attempts. Recheck combined evidence and affected findings on the runner and host.
- [x] Reconcile interrupted publication in the same job and demonstrate safe retry without repeating exercise using scripted GitHub responses.
- [ ] Prove a one-of-three edit through GitHub, including the retained hashes, updated report, issue comment replay and rollback. Enable dispatch only after review.
