# Tasks: Outside Calls, Sign-In and Macs

One task per pull request. Each names its side (`fcx`, `fc-runner` or
`shared`), the spec requirements it implements, its inputs, its outputs, its
acceptance test and the docs pages it completes. The acceptance test is the
red step: write it first and watch it fail. A task is done when its test
passes, its docs pages are written, and `openspec validate --specs` still
passes.

Numbering carries on from phase 2's tasks 25 to 42, so "task N" still names
one task across the project. These tasks land before task 25. Requirements
in this change's `specs/` folder are folded into their living specs, with
their anchors, by the task that builds them.

Task 46 does not depend on 43 to 45, so it may land first.

## 43. The Gateway

- **Side:** fc-runner (`internal/runner/gateway`, `internal/runner/sandbox`), shared (`internal/core/injection`, `internal/core/deps`)
- **Spec:** dependencies, "Every outside call goes to a gateway inside the run network", "The gateway answers in a fixed order" (fake files and refusal), "The gateway's control path is closed to the app", "Every outside call is evidence"
- **Inputs:** the build proxy helper (`internal/runner/app/helper.go`) and `StartBrowser` (`internal/runner/sandbox/browser.go`) as the pattern for a helper container; `freeze.go` for the compose model.
- **Outputs:** an `fc-gateway` helper subcommand in the static `fc-runner`, started on the run network with the usual hardening and no route out. A CA made per run; its key stays in the gateway. Proxy and CA bundle variables added to every service in the frozen model. Fake files read from `fc/fakes/<host>.yml` in the head and matched by method, host, path and named body fields. A refusal is a fast 502 with an `X-FC-Refused` header. A control path under a random token, for the runner to read the call log. The log becomes a `network` evidence item per criterion attempt, with bodies redacted on write. A `DEPS` marker family. The warning `dependency_refused` naming hosts. `fcx doctor` lists the outside hosts the app called during boot. The report gains an "Outside calls" section listing calls, the fake files used and those the change touched.
- **Acceptance test:** table tests for fake file matching, refusal, the control path refusing a request without its token, redaction of logged bodies, `DEPS` neutralising, and the CA key never written outside the gateway. A live Docker test: the notes app calls a payments host; with a fake file the call is answered and logged as evidence; without one it is refused and the run warns `dependency_refused` naming the host.
- **Docs:** new `docs/how-to/fake-outside-calls.md`; `docs/explanation/how-a-run-works.md`; `docs/explanation/security-model.md`; `docs/explanation/data-and-privacy.md`; `docs/how-to/read-a-report.md`; `docs/how-to/troubleshoot-a-run.md`; `docs/how-to/check-your-setup-with-fcx-doctor.md`; the glossary (gateway, fake file).

- [ ] 43.1 Red
- [ ] 43.2 Green
- [ ] 43.3 Docs; fold the requirements into `openspec/specs/dependencies/`

## 44. Synthesised Answers and Placeholders

- **Side:** fc-runner (`internal/runner/gateway`, `internal/runner/stages/exercise`), shared (`schemas/model/`)
- **Spec:** dependencies, "The gateway answers in a fixed order" (synthesis), "Synthesis runs outside the sandbox and is grounded in the app", "Apps get placeholder credentials, never real ones"
- **Inputs:** the gateway from task 43; the `ModelClient` port; the AWS event stream decoder and the OpenAI and Anthropic SDKs' stream readers for the encoder tests.
- **Outputs:** the gateway parks a call no fake file answers; the runner takes it over the control path and makes the model call as a durable step. The prompt carries the redacted request, earlier calls to the host in the attempt, the files that name the host or path (diff first), the criterion and seed files. The answer is checked against `schemas/model/synthesised-answer.schema.json`; a bad one is refused. A per-run cache by request shape, and a cap that is a default to tune. Encoders for OpenAI, Anthropic and Bedrock Converse, streaming and not. Each answer is written as a draft fake file in the run folder. The manifest key `dependencies.synthesise` (default `true`). The warning `dependency_synthesised` and a `synthesised` mark on criterion results. Placeholders for well-known SDK variables the compose model leaves unset, added to redaction.
- **Acceptance test:** with a fake model client: a schema-invalid answer is refused; the cap refuses the call after it; a repeated request hits the cache; a draft fake file is written and, committed, answers the next run; call-site files are found from the diff. Each encoder's output reads back through that vendor's own decoder. Placeholders are set only when unset and never appear in evidence. The live notes test synthesises an answer on its first run and answers from the committed draft on its second.
- **Docs:** `docs/how-to/fake-outside-calls.md` (synthesis, drafts, placeholders); `docs/explanation/evidence-and-verdicts.md` (synthesised marks); `docs/explanation/data-and-privacy.md` (what synthesis sends to the model); `docs/how-to/choose-a-model.md`; `docs/how-to/write-a-manifest.md`; the glossary (synthesised answer, placeholder).

- [ ] 44.1 Red
- [ ] 44.2 Green
- [ ] 44.3 Docs

## 45. Wider Fit: the Browser, CLI-Only Apps and Dockerfiles

- **Side:** fc-runner (`internal/runner/browser`), fcx (`internal/host/scaffold`), shared (manifest schema)
- **Spec:** exercise-and-evidence, "The browser gets faked hosts' answers from the gateway"; manifest-and-boot, "A CLI-only app needs no health check or base URL", "fcx init drafts a Dockerfile when the repo has none"
- **Inputs:** the browser's `route("**")` handler and the target lock table test; `fcx init`'s scaffold.
- **Outputs:** the route handler fulfils a request to a faked host from the gateway and aborts every other origin as before. `app.health` and `app.base_url` become optional when `surfaces` names only `cli`; such a run skips the health wait, the sweep and the browser. `fcx init` drafts a Dockerfile for Node, Python, Go and Rails, marked TODO.
- **Acceptance test:** new rows in the target lock table test (a faked host is fulfilled, an unknown host is still aborted, a WebSocket to a faked host is refused). A CLI-only manifest validates and a CLI criterion verifies against a test CLI app. `fcx init` on each fixture repo writes a Dockerfile that builds.
- **Docs:** `docs/explanation/what-it-works-with.md` (fit table, "Not Supported Yet", "Out of Scope"); `docs/how-to/write-a-manifest.md`; `docs/explanation/security-model.md` (the target lock).

- [ ] 45.1 Red
- [ ] 45.2 Green
- [ ] 45.3 Docs

## 46. Runs on a Mac

- **Side:** fcx (`internal/host/launch`), fc-runner (`internal/runner/sandbox`)
- **Spec:** distribution, "The image carries everything a run needs"; cli-and-local, the runner mode; phase 2 task 35; ADR 0015
- **Inputs:** the release image; the invoices app.
- **Outputs:** phase 2 task 35's outputs: the runner joins each run network from its container and leaves before removal, opening no port. `fcx` picks a runner mode from `FC_RUNNER` (default `container` on macOS, `host` elsewhere) and in container mode runs the image of its own version (or `FC_RUNNER_IMAGE`) with the Docker socket, the repository and run folder at their host paths, the allowlisted environment and `FC_SELF_CONTAINER`. AWS profile and SSO logins are resolved on the host into short-lived environment values. `fcx doctor` names the mode.
- **Acceptance test:** phase 2 task 35's test; a table test for the mode choice; a Linux CI job runs a verify in container mode and leaves no network or container behind. A manual check on a real Mac before release.
- **Docs:** new `docs/how-to/run-on-a-mac.md`; `README.md`; `docs/index.md`; `docs/explanation/what-it-works-with.md`; `docs/how-to/install-the-cli.md`; `docs/how-to/check-your-setup-with-fcx-doctor.md`; `docs/how-to/troubleshoot-a-run.md`; `docs/how-to/releasing.md`; `docs/explanation/how-a-run-works.md`; `docs/explanation/security-model.md`; open question 10 closed. Tick task 35 in phase 2's list.

- [ ] 46.1 Red
- [ ] 46.2 Green
- [ ] 46.3 Docs

## 47. Sign-In Without a Real Provider and the Next Contract Version

- **Side:** fc-runner (`internal/runner/auth`, `internal/runner/gateway`, `internal/runner/browser`), shared (`internal/contract`, schemas)
- **Spec:** manifest-and-boot, "Test users sign in without a real provider"; run-contract, "the next contract version"
- **Inputs:** `auth.users` and the login code in `internal/runner/live/session.go`.
- **Outputs:** `password_env` optional. The gateway answers OIDC discovery, JWKS and the token endpoint, and Cognito `InitiateAuth`, for hosts named in `auth.provider`, with a key pair made per run. A minted token per test user with its claims from `auth.users`. A `token` login whose setup command prints JSON sessions per role, checked against a schema. `auth.token_in` puts a token into the browser as a cookie, local storage or a header. Tokens are redacted. Use the next major if 3.0 has shipped, otherwise keep 3.0; examples regenerated.
- **Acceptance test:** a minted token verifies with go-oidc and with a Cognito-style JWT check, and fails with a foreign key; the `token` login rejects output that fails its schema; a token in local storage signs the browser in on a test app; a 2.0 result is refused by a 3.0 `fcx`; `scripts/validate_examples.py` passes.
- **Docs:** new `docs/how-to/sign-in.md`; `docs/reference/run-contract.md`; `docs/how-to/write-a-manifest.md`; `docs/explanation/security-model.md`; the regenerated manifest and CLI references and llms files. Last, check every page in the plan's docs list, and retry icarus-ai on a Mac.

- [ ] 47.1 Red
- [ ] 47.2 Green
- [ ] 47.3 Docs and the closing check
