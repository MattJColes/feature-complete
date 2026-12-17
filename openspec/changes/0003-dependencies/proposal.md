## Why

Phase 1's gate is "boots and verifies your own repos locally". The first
real app tried outside this repo, icarus-ai, showed two reasons it is not
met yet.

- **Outside calls fail.** Its backend calls Bedrock, S3 and Cognito. In the
  sandbox those calls fail with DNS errors, nothing says why, and the
  criteria that need them cannot pass. ADR 0005 told authors to point such
  calls at stubs, but nothing helped them do it.
- **A Mac cannot run a verify.** `fc-runner` reaches the sandbox at container
  addresses that Docker Desktop hides inside its virtual machine. A
  developer on a Mac had to push to CI to see a run.

Sign-in made it worse: the app signs in through Cognito, and its web client
draws on a canvas the browser cannot fill in.

This change closes those gaps before phase 2 builds on them. Phase 2 has not
started (task 25 is open), and its gate cases need real apps to run.

## What Changes

- **A gateway answers outside calls** (ADR 0014). Every outside HTTP(S) call
  from the app goes to `fc-gateway` inside the run network. It answers from
  a committed fake file, then with an answer a model writes, then refuses.
  Model-written answers are saved as draft fake files to commit. Closed
  egress is unchanged.
- **Synthesis is grounded in the app.** The model sees the request, earlier
  calls in the attempt, the code that reads the response, the criterion and
  the app's seed files. Model APIs get a real answer to the app's prompt in
  the vendor's wire format.
- **Placeholder credentials.** Apps that need a key to start get a fake one.
  No real key enters the run.
- **Sign-in without a real provider.** The gateway acts as an OIDC or JWT
  provider with a key made for the run, and `fcx` mints a token per test
  user. A `token` login takes sessions the app prints itself. Either token
  can go straight into the browser. `password_env` becomes optional.
- **Wider fit.** The browser gets faked hosts' answers from the gateway. A
  CLI-only app needs no health check or base URL. `fcx init` drafts a
  Dockerfile when the repo has none.
- **Runs on a Mac** (ADR 0015). On macOS `fcx` runs `fc-runner` in the
  release image, which joins each run network. This does phase 2 task 35
  early.
- **Contract 3.0.** `password_env` becomes optional, `app.health` and
  `app.base_url` become optional for CLI-only apps, and the warnings and
  login modes gain values.
- **Docs say what is not supported yet**, with a workaround for each, and
  what is out of scope.

## Out of Scope

Outside services that are not HTTP (SMTP, Kafka, a hosted Postgres URL),
gRPC and other binary APIs, mobile and desktop apps, infrastructure as code,
and native Windows.

## Not Yet

Routing a host to a local emulator for the user, a recording tool and HAR
import, ignore rules, magic-link and hosted sign-in pages, UI login across
redirects, an agent tool that sets a fake's next answer, OpenAPI checks, a
gate setting for synthesised answers, and seed or fake drafting in
`fcx init`. Each waits for a real user to need it.

## Impact

- New: `internal/runner/gateway` and the `fc-gateway` helper,
  `internal/core/deps`, `schemas/model/synthesised-answer.schema.json`, a
  `DEPS` marker family in `internal/core/injection`, `internal/runner/auth`
  for minted tokens.
- Changed: `internal/runner/sandbox` (freeze, helpers, run network joins),
  `internal/runner/browser` (route handler), `internal/host/launch` (runner
  mode), `internal/host/scaffold` (Dockerfile drafts), the manifest, request
  and result schemas, and `internal/contract` (3.0).
- Specs: a new `dependencies` capability; `manifest-and-boot`,
  `exercise-and-evidence`, `run-contract`, `sandbox-hardening`,
  `distribution` and `cli-and-local` change.
- Decisions: ADR 0014 and ADR 0015, with amendments to ADR 0005 and ADR
  0012. Open question 10 closes; question 26 on resetting data opens.
