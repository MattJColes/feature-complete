# Contributing

See the [route to 1.0](plan/README.md#route-to-10) for current work.
Issues that challenge a design decision are welcome; the decisions and their
reasons are in [`docs/decisions/`](docs/decisions/).

Once code lands:

- Work test first: write the failing acceptance test, then the code.
- Use [conventional commits](https://www.conventionalcommits.org/) for commit
  messages and pull request titles.
- Keep docs in the same pull request as the behaviour they describe, and
  follow [`docs/how-to/write-docs.md`](docs/how-to/write-docs.md). The docs
  checks run with `uv run --group dev pytest tests -q` and
  `uv run --group docs mkdocs build --strict`.
- Report security problems privately, as described in [SECURITY.md](SECURITY.md).

[AGENTS.md](AGENTS.md) has the rules that coding agents and humans both follow.

## Run the Docker suite

From a clean checkout on Linux or a Mac with Docker running, install Go
as specified in `go.mod`, FFmpeg (including ffprobe) and Chrome or Chromium.
On a Mac, share the checkout and temporary directory with Docker Desktop.
Use a local Docker socket. The Mac tests build the runner image from
this checkout. Set `FC_TEST_CHROME` if your browser is outside the usual
locations. Check for both libx264 and libwebp_anim in `ffmpeg -encoders`.
If the Homebrew build lacks WebP, install `ffmpeg-full` and run
`export PATH="$(brew --prefix ffmpeg-full)/bin:$PATH"` in this shell.

Run this from the repository root.

```sh
FC_REQUIRE_DOCKER=1 FC_REQUIRE_FFMPEG=1 FC_REQUIRE_BROWSER=1 \
  go test -race -p 2 -parallel 2 -count=1 -timeout 30m -v ./...
```

Limit both packages and parallel tests within each package to two. This
reduces contention for Docker subnets. Each sandbox can use three networks. If Docker
reports exhausted address pools, check `docker network ls` and retry with
`-p 1` after other runs finish. A network creation failure precedes gateway
startup. For a gateway timeout, record the container state and whether
the helper reported listening. A listening message confirms that the
helper bound its port. The host may still be unable to reach it. On macOS,
these Go tests dial the container from the host. The [release runner](docs/decisions/0015-runner-in-a-container-on-macos.md)
joins the run network instead. Repeat the failing test on its own.

```sh
FC_REQUIRE_DOCKER=1 go test -race -count=1 -v ./internal/runner/live \
  -run '^TestMapInitDraftsTheInvoicesAppWithoutSubmittingAnything$'
```

Record the revision, OS, architecture, Docker version, failures and skips
on [#271](https://github.com/MattJColes/feature-complete/issues/271).
Compare `docker network ls` and `docker ps -a` before and after teardown.
Hosted macOS CI skips Docker. It cannot replace a Mac run with Docker.

For a single Linux host, select **Linux Docker acceptance** in Actions
and run it on `main`. The job tests the selected commit without model
keys. It lists failures and skips in the summary. Compare the Docker IDs
in the log. Any change to the network or container set fails the job.
The separate mutation image checks can skip when their image is absent.
