## 1. Define proof

- [x] 1.1 Pair wrong and right HTTP bodies, browser properties, CLI output and worker effects in runner and post fixtures. Include a stale target, invalid redaction, a disputed failure and a mixed version.
- [x] 1.2 Version schemas, examples, run keys and model replies. Show the expected observation before exercise and preserve author corrections.

## 2. Enforce proof

- [x] 2.1 Share check evaluation and validate target identity, window, surface, assertion and outcome on both sides.
- [x] 2.2 Apply C5, report missing proof with a retry action and update ADR 0009 and the living requirements.
- [x] 2.3 Rehearse migration and rollback, validate examples and archive after parity tests pass.

## Verification

The run key format retains its independent `fc/1` version. The same head
still identifies the same change. A mismatched contract stops reuse before
any saved data is replaced, including with an explicit output folder.
The GitHub cache and selective replay are tracked in #331 and #302.

Sixteen runner and host cases cover C7, missing outcome proof, disputed
and failed checks across four targets. The 4.5 and 5.0 binaries refused
each other’s requests and reports. The original report hashes matched
after rollback. See #273 and #284. This is local contract evidence only.
