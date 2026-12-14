# Durable Evidence Spike

A throwaway spike. It checks the riskiest assumption in
[0007](../../docs/decisions/0007-durability.md) and
[0012](../../docs/decisions/0012-browser-automation.md): a Go harness on DBOS
with SQLite survives SIGKILL mid-run, resumes the same workflow ID, records
browser evidence, and never runs a side-effecting tool twice.

Results are in [FINDINGS.md](FINDINGS.md).

## What You Need

- Linux with Docker running (`docker ps` works).
- Go 1.24 or later. `GOTOOLCHAIN=auto` (the default in `run.sh`) fetches Go
  1.26, which DBOS v1.10.0 needs.
- `/usr/bin/ffmpeg` with libx264. Set `FC_SPIKE_FFMPEG` to use another copy.
- Network access to `registry.npmjs.org`, `nodejs.org` and `cdn.playwright.dev`
  the first time, for the Playwright driver, Node and Chromium.

## Run It

```sh
./run.sh
```

It takes about 40 seconds once downloads are cached. It ends with `== PASS`,
or `FAIL: <reason>` and a non-zero exit.

`run.sh` does this:

1. Builds the harness and the sample app. The app is a static Go binary in a
   `FROM scratch` image, so no base image is pulled.
2. Installs the Playwright driver and Chromium (a no-op when present).
3. Starts the app on a `docker network create --internal` network and checks
   the host can reach it.
4. **Run A** hangs inside the replay-safe `screenshot` step. The script
   sends SIGKILL.
5. **Run B** relaunches with `-wait-only`. It never calls `RunWorkflow`, so
   only `dbos.Launch` can recover the run. It hangs inside `submit_form` after
   the POST reached the app, and gets SIGKILL.
6. **Run C** relaunches with `RunWorkflow` and the same ID. It must finish
   with `submit_form` reported `interrupted` and the app's count still 1.
7. **Run D** runs the same command again. No tool may run.
8. **Runs E to G** use a second run key. E is killed inside `submit_form`.
   F relaunches under a different `ApplicationVersion` with a 15 second
   timeout. G relaunches under the original version.
9. Removes the containers and the network, even on failure.

## Output

Everything goes to `output/`, which git ignores.

| Path | What it is |
|---|---|
| `evidence.json` | Evidence items (kind, path, sha256, size, media type, criterion ID, source, epoch) plus every tool result |
| `c1-video.mp4` | H.264 transcode of the resumed attempt's WebM |
| `c1-preview.gif` | 10 fps, 640 px GIF preview, under 5 MB |
| `c1-screenshot-*.png` | Screenshots from the `screenshot` and `submit_form` tools |
| `c1-network.har.zip` | HAR with bodies attached, in one zip |
| `c1-trace.zip` | Playwright trace |
| `c1-app-count.json` | The app's counter, read after resume |
| `tool-calls.jsonl` | One line per tool body that really ran, with its epoch |
| `run-*.log`, `run-summary.txt`, `app.log` | Logs of each run, the summary and the app |
| `raw/<epoch>/` | Raw WebM per process boot, including killed ones |
| `state/fc-spike.db` | The DBOS system database |
| `version-check/` | Output of runs E to G |

## Files

- `main.go`: the harness. One parent workflow per run key, one child
  workflow per criterion attempt, one DBOS step per tool call.
- `sampleapp/`: the app under test and its Dockerfile.
- `run.sh`: the kill and resume driver.

## Knobs

| Setting | Effect |
|---|---|
| `FC_SPIKE_HANG_AT` | `screenshot:before`, `screenshot:after`, `submit_form` or `read_count`: print a marker and block there |
| `-wait-only` | Skip `RunWorkflow`; wait on `RetrieveWorkflow` after `Launch` |
| `-app-version` | DBOS `ApplicationVersion` (default `spike+contract.1`) |
| `FC_SPIKE_FFMPEG` | ffmpeg path (default `/usr/bin/ffmpeg`) |
