# Durable Evidence Spike: Findings

- **Date:** 2026-12-14
- **Question:** Can a Go harness on DBOS with SQLite survive SIGKILL mid-run,
  resume the same workflow ID, record browser evidence with playwright-go,
  and never run a side-effecting tool twice?
- **Answer:** Yes, with the changes listed under
  [Changes This Forces on the Specs](#changes-this-forces-on-the-specs).

How to reproduce: [README.md](README.md). Everything below marked
"measured" comes from one `./run.sh` run on 2026-12-14 at 22:56 UTC, unless
it names a separate experiment. One run is not a benchmark.

## Exact Versions

| Thing | Version |
|---|---|
| Go toolchain | go1.26.0 linux/amd64, fetched by `GOTOOLCHAIN=auto` (local Go was 1.24.7) |
| `go.mod` | `go 1.26.0` (`go mod tidy` rewrote `go 1.26`) |
| DBOS Transact Go | `github.com/dbos-inc/dbos-transact-golang` v1.10.0 |
| SQLite driver | `modernc.org/sqlite` v1.62.0 (pure Go, via `dbos/driver/sqlite`) |
| playwright-go | `github.com/mxschmitt/playwright-go` v0.6401.0 (see below for the path) |
| Playwright driver | 1.64.1 (`playwright-core`), with Node v24.21.0 that it downloaded |
| Browser | Chrome for Testing 156.0.8078.4: Playwright `chromium` v1248 and `chromium-headless-shell` v1248 |
| Playwright ffmpeg | v1013 (downloaded by `install chromium`, used for WebM recording) |
| Transcode ffmpeg | `/usr/bin/ffmpeg` 6.1.1-3ubuntu5, libx264 0.164.3108 |
| Docker | 29.9.3 client and server |
| Kernel | Linux 6.18.44 |

## What Worked

**Recovery on Launch.** `dbos.Launch` recovered the pending parent and child
workflows by itself: the log says `Recovered pending workflows count=2` on
each relaunch. Run B never called `RunWorkflow`. It only called
`RetrieveWorkflow` and waited, and the run still moved on to `submit_form`.

**Same ID after a kill.** Run C called `RunWorkflow` with the run key after
`Launch`. The default reuse policy (`ReturnExisting`) gave back a handle to
the workflow `Launch` had already re-queued. It did not start a second
execution. Both workflows ended `SUCCESS` with the same IDs.

**Replay-safe tool re-runs.** Run A died inside the `screenshot "before"`
step after writing the PNG. Run B ran that step again in a new epoch.
`evidence.json` lists the PNG from run B's epoch, and its hash checks out.

**Side-effecting tool never runs twice.** Run B died inside `submit_form`
after the POST reached the app (app count 1). On resume, `submit_form`
returned `interrupted` and did not post again. The app's count stayed at 1,
and `c1-app-count.json`, read after resume, shows `"count":1`.
`tool-calls.jsonl` shows exactly one `executed (POST sent)`.

The design that works: two DBOS steps per side-effecting call.

1. `tool.submit_form.intent` records the arguments and the process epoch.
2. `tool.submit_form` runs the tool. Its body first compares the intent's
   epoch with the current epoch. If they differ, the call began in a process
   that died, so it returns `interrupted`.

If step 2 had finished before the crash, DBOS returns its recorded output
and the body never runs, so a finished call is never mistaken for an
interrupted one. The check must sit inside the step body. Branching in the
workflow on "was this replayed" would change the step sequence, and DBOS
workflows must call the same steps in the same order.

**Completed run is idempotent.** Run D ran the same command after success.
It returned the recorded result. No tool body ran.

**Child workflows with slashes in the ID.** The criterion attempt ran as
`<run key>/c/1/a/1` on SQLite with no trouble.

**Evidence.** Every item in `evidence.json` was re-hashed when the manifest
was written, and all matched. The MP4 plays (H.264, yuv420p, faststart). The
GIF is far under the 5 MB cap. A frame from the MP4 shows the form with
"Submissions so far: 1".

**Host reaches an `--internal` network.** On this host, plain `curl` to the
container's address on the internal bridge (`172.18.0.2:8080`) worked, and so
did Chromium launched on the host. So the host-browser shortcut in 0012
works here. The Playwright server container route (`BrowserType.Connect`)
was not needed, so it was not tested.

**Downloads through the proxy.** `go run
github.com/mxschmitt/playwright-go/cmd/playwright install chromium` fetched
the driver from `registry.npmjs.org`, Node from `nodejs.org`, and Chromium,
the headless shell and ffmpeg from `cdn.playwright.dev`. It took 25 seconds.

## What Broke or Surprised

**The playwright-go import path in 0012 does not build.** v0.6401.0
declares `module github.com/mxschmitt/playwright-go`. Requiring it as
`github.com/playwright-community/playwright-go@v0.6401.0` fails:

```text
go: github.com/playwright-community/playwright-go@v0.6401.0 requires
github.com/playwright-community/playwright-go@v0.6401.0: parsing go.mod:
	module declares its path as: github.com/mxschmitt/playwright-go
	        but was required as: github.com/playwright-community/playwright-go
```

The change happened at v0.6100.0. v0.5700.1 is the last release under the
`playwright-community` path. The GitHub repository is still
`playwright-community/playwright-go`. Go code imports
`github.com/mxschmitt/playwright-go`.

**A new application version hangs instead of starting fresh.** Run E was
killed under `ApplicationVersion` `spike+contract.1`. Run F relaunched under
`spike2+contract.1` and called `RunWorkflow` with the same ID. `Launch`
recovered nothing, as expected. But `RunWorkflow` returned the old PENDING
workflow's handle, and `GetResult` waited until the 15 second timeout killed
it (exit 124). No tool ran. Run G, back on `spike+contract.1`, recovered it
and finished. It also logged `Current application version is not the
latest`, so DBOS remembers versions it has seen. This contradicts 0007's line
"A different version starts a fresh run under the same key".

**After SIGKILL, the state lives in the `-wal` file.** DBOS opens SQLite in
WAL mode. In a separate experiment, after a kill the files were `s.db` 4,096
bytes, `s.db-wal` 1,396,712 bytes and `s.db-shm` 32,768 bytes. A copy of
`s.db` alone failed with `no such table: workflow_status`. After a clean
shutdown the WAL is folded back, and the final run left a single 278,528
byte `fc-spike.db`. A CI cache that saves only `*.db` after a crash loses
the run.

**Recording is only saved on close.** HAR, trace and video are written when
the context closes or tracing stops. In the killed processes:

- The trace and the HAR were never written.
- While recording, the WebM on disk was 0 bytes.
- The Node driver and Chromium exited within 0.2 seconds of the harness
  dying (they see stdin close). No processes were left 1 second after either
  kill in the final run.
- On that exit, the driver often saved a playable partial WebM. Measured: 5
  of 6 kills in a separate experiment gave a 1.28 to 1.32 second clip, and 1
  gave 0 bytes. The final run kept 15,183 and 24,901 byte clips. An earlier
  full run kept two 0 byte files.

So partial video from a dead attempt is luck, and only on the same disk. A
pre-empted CI machine keeps none of it. Screenshots written to disk inside a
finished step do survive.

**Orphan evidence from an interrupted call.** The killed `submit_form` wrote
`c1-screenshot-submitted.png` before dying. Nothing recorded it, so it is not
in `evidence.json`, but it is still in `output/`.

**HAR `attach` with a `.har` path is not self-contained.** It writes the
bodies as loose sidecar files beside the HAR, and the HAR points at them by
name (`"_file": "26e6...html"`). Copying the `.har` alone loses the bodies. A
path ending `.zip` makes Playwright pack `har.har` and the bodies into one
file. The spike uses `c1-network.har.zip`.

**`Tracing.Start{Sources: true}` packs the runner's own Go source.** The
trace held 10 `src/*.go` files: `main.go` (the harness), playwright-go and
DBOS sources from the call stack. It is not secret here, but it is runner
code in every evidence bundle and of no use for judging the app.

**The driver is bigger than 0012 says.** Measured on disk: driver with Node
135 MB, `chromium-1248` 403 MB, `chromium_headless_shell-1248` 273 MB. 0012
says "about 50 MB" for Node and the driver. `install chromium` fetches both
the full browser and the headless shell. Headless launches use the shell.

**The pre-installed Chromium did not fit.** `/opt/pw-browsers` held Chromium
1243 (for Playwright 1.63). Driver 1.64.1 wants 1248, so it downloaded 1248
alongside.

**`git diff HEAD` misses untracked files.** The first run key used
`git diff HEAD | sha256sum` as the worktree digest. The spike's files were
all untracked, so the digest was `e3b0c442...`, the hash of empty input. A
new untracked file would not change the run key. `run.sh` now also hashes
untracked, non-ignored files.

## Measured Facts From This One Run

| Fact | Value |
|---|---|
| `run.sh` wall time, all seven runs (15 s of it is run F's timeout) | 39.7 s |
| Run C: process start to `Launch` returned, recovery included | 3 ms |
| Run C: recovery logged to `submit_form` returning `interrupted` | 4 ms |
| Run C: recovery to browser context ready | 662 ms |
| Run C: process start to workflow `SUCCESS` | 4,006 ms (4,021 ms wall) |
| Run C: stop trace, close context, MP4 and GIF encodes | 0.95 s |
| Run D (already finished): wall time | 16 ms |
| Recovery attempts after two kills (parent and child) | 3 each |
| App submissions, main run key | 1 |
| MP4 | 9,226 bytes, 1280x720, H.264, yuv420p, 25 fps, 3.24 s |
| GIF | 16,893 bytes, 640x360, 3.2 s |
| `c1-trace.zip` | 151,902 bytes |
| `c1-network.har.zip` | 2,176 bytes, 2 entries |
| Screenshots | 12,383 bytes (before), 12,245 bytes (after) |
| Live driver or browser processes 1 s after each SIGKILL | 0 |

## Not Tested

- `BrowserType.Connect` to a Playwright server container. The host path
  worked, so it was not needed. `Video.SaveAs` was used anyway and works
  locally.
- That the app container cannot reach the internet. The `scratch` image has
  no tools to probe with.
- Running Chromium without `--no-proxy-server`. The spike always passes it.
- The `WithMaxRecoveryAttempts(5)` cap being hit.
- `WorkflowIDReusePolicyReject`, `RecoverWorkflows` across versions and
  `ForkWorkflow`.
- A second criterion attempt after an `interrupted` one. The spike's fake
  agent carries on in the same attempt.
- gVisor, CI caching and a real CI runner.

## Changes This Forces on the Specs

1. **0012, import path.** Use `github.com/mxschmitt/playwright-go` v0.6401.0
   in `go.mod` and imports. Keep the GitHub URL for links. Note that the path
   changed at v0.6100.0.
2. **0007, version change.** The run key alone cannot be the workflow ID if
   a new version must start fresh. With `ReturnExisting`, a PENDING workflow
   from another version is returned and `GetResult` blocks forever. Before
   starting, look the ID up (`GetWorkflowStatus`, or start with
   `WithWorkflowIDReusePolicy(WorkflowIDReusePolicyReject)` and catch
   `ErrWorkflowIDInUse`). Then:
   - `SUCCESS` or `ERROR`: return the recorded result.
   - `PENDING` on this version: wait on `RetrieveWorkflow`; `Launch` has
     already recovered it.
   - `PENDING` on another version: cancel it and start
     `<run key>/r/<n>`, with `n` counting fresh starts. Add `r/<n>` to the
     run key glossary entry.
3. **0007, state location.** Cache the whole `.fc/state/` directory, not one
   file. After a crash the state is in `<file>-wal`. Say "one SQLite database
   per run (the `.db` file and its `-wal` and `-shm` files)".
4. **0007, side-effecting tools.** Write down the two-step pattern above:
   an intent step that records the epoch, then an execute step whose body
   returns `interrupted` when the intent's epoch is not the current one. The
   epoch is a random ID per process boot, generated outside DBOS.
5. **0007, Launch does the recovery.** Replace "`dbos.Launch(ctx)` recovers
   pending workflows" with what was seen: `Launch` re-queues this executor's
   PENDING workflows of the same version (parent and children) before it
   returns. Calling `RunWorkflow` with the same ID afterwards is safe and
   returns that execution. Each recovery adds one to `attempts` (3 after
   two kills). The exact cut-off at the cap of 5 was not tested.
6. **0007, worktree digest.** Define `worktree_digest` over tracked changes
   and untracked, non-ignored files. `git diff HEAD` alone misses new files.
7. **0012, HAR.** Keep `RecordHarContent: attach`, but give `RecordHarPath`
   a `.zip` name, so the HAR and bodies are one evidence file with media type
   `application/zip`. Or use `embed` for a single `.har`.
8. **0012, tracing.** Set `Sources: false`. `true` copies `fc-runner`'s Go
   source into every trace.
9. **0012, interrupted evidence.** Say that a killed attempt's video, HAR and
   trace are lost (a partial WebM may survive on the same disk, but not on a
   new CI machine). Per-call screenshots inside finished steps survive. Files
   written by an interrupted call that no step recorded should be listed as
   unverified or removed, never silently left behind.
10. **0012, sizes and hosts.** Driver and Node are 135 MB, not about 50 MB.
    Chromium 1248 is 403 MB and the headless shell 273 MB. Add
    `cdn.playwright.dev` to the download hosts, beside `registry.npmjs.org`
    and `nodejs.org`. Pin the browser revision (1248 for driver 1.64.1) in
    the image. Consider `install --only-shell chromium` (not tested here).
11. **0005 and 0012, host reach.** Confirmed on this host (Docker 29.9.3,
    Linux 6.18): the host reaches containers on an `--internal` bridge, so a
    local run can launch the browser on the host. Pass `--no-proxy-server`
    to Chromium and use proxy-free HTTP clients for sandbox targets. Hosts
    like this one set `HTTPS_PROXY`, and sandbox traffic must never go
    through it.
12. **Minimum Go.** `go mod tidy` writes `go 1.26.0`. `GOTOOLCHAIN=auto`
    fetched it without trouble.
