---
description: How fc-runner drives a browser from Go with playwright-go, where the browser runs, and how recordings become MP4, GIF, trace and HAR evidence.
---

# 0012: Browser Automation With playwright-go

- **Status:** accepted; checked by the [spike](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md); on macOS the runner runs in the release image ([0015](0015-runner-in-a-container-on-macos.md))
- **Date:** 2026-12-14

## Context

Evidence needs video, screenshots, Playwright traces and HAR files. Playwright
produces all four. The Go options are playwright-go (a client for
Playwright's own driver) and chromedp (Chrome DevTools Protocol only, with no
trace or HAR format).

## Decision

Use playwright-go v0.6401.0, which pins Playwright driver 1.64.1 and Node
24.21.0 (`run.go`), and Chromium revision 1248 (Chrome for Testing
156.0.8078.4). Its Go module path is `github.com/mxschmitt/playwright-go`;
the repository is still `playwright-community/playwright-go`, but the module
path changed at v0.6100.0, and requiring the old path fails ("module
declares its path as"). The spike found this. Playwright's latest release on
2026-12-14 is 1.66.0; the driver version follows playwright-go.

**Where the browser runs.** The browser must reach the app on the sandbox's
internal network and nothing else. A Playwright server container joins the
run network, and `fc-runner` connects with `BrowserType.Connect`. Task 11
built and tested this path:

- The image is the pinned `mcr.microsoft.com/playwright:v1.64.1-noble`
  plus the driver's own `package` folder, so `run-server` matches the
  driver exactly. The image has the browsers but not the Playwright
  package. The build has no `RUN` step and needs no network beyond the base
  image.
- The endpoint path is a random token (`run-server --path`), so the app on
  the same network cannot drive the browser.
- The runner asks for the full `chromium` channel through the
  `x-playwright-launch-options` header. The server ignores `args` from a
  client unless started `--unsafe`, so `--no-proxy-server` cannot be passed.
  A managed Chrome policy in the image does the job instead: `ProxyMode:
  direct`, and `HSTSPolicyBypassList` with the app's single-label hosts.
  Chrome preloads `app`, `dev` and `page` as HTTPS-only top-level domains,
  so `http://app:3000` fails with `ERR_SSL_PROTOCOL_ERROR` without it. The
  headless shell reads no policy, which is why the full channel is used.
- Recording paths: the video is written in the server container's tmpfs
  and copied back with `Video.SaveAs`; the trace and HAR land on the
  runner's side directly.

The host-browser shortcut this ADR first allowed is dropped. The host
cannot resolve compose service names, so it would need `--host-resolver-rules`,
and the HSTS bypass is a managed policy, which on Linux only root can set
under `/etc`. The container path also keeps the browser inside the closed
network. The target lock in code
([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)) is the second
layer, and the HTTP tool uses a client with no proxy.

**Recording.** Per [criterion](../reference/glossary.md#criterion) attempt, one browser context with:

- `RecordVideo{Dir, Size}`: WebM with VP9, saved when the context closes.
  Over a remote connection `Video.Path()` throws, so the runner uses
  `Video.SaveAs()`.
- `Tracing.Start{Screenshots: true, Snapshots: true, Sources: false}` and
  `Tracing.Stop{Path}` for `trace.zip`. `Sources: true` would copy
  `fc-runner`'s own Go source into every trace.
- `RecordHarPath` ending in `.zip`, with `RecordHarContent: attach` and
  `RecordHarMode: full`, saved when the context closes. A `.har` path with
  `attach` leaves the bodies as loose files beside it; a `.zip` path packs
  them into one evidence file (`application/zip`).
- `ServiceWorkers: block`, so routing sees every request.

**Transcoding.** The runner image's ffmpeg turns the WebM into the outputs
below. The ffmpeg Playwright installs only encodes VP8 WebM, so it cannot.
The WebM becomes:

- MP4: `-c:v libx264 -pix_fmt yuv420p -movflags +faststart`, so it plays
  inline on GitHub and GitLab;
- a GIF preview: two-pass palette, 10 fps, 640 px wide;
- an animated WebP preview at the same size when the GIF is 5 MB or more.
  When that is over the cap too, the preview is dropped and the MP4 stays.

**Accessibility.** axe-core 4.14.1 (MPL-2.0) is injected with
`Page.AddScriptTag` and run with `Page.Evaluate("axe.run()")`. The axe source
is vendored and its licence kept beside it.

**Interrupted attempts.** Video, HAR and trace are written only when the
context closes or tracing stops. A killed attempt loses its trace and HAR;
a partial WebM sometimes survives on the same disk and never on a new CI
machine. Photos written inside a finished step survive. A file written by an
interrupted call that no step recorded is removed before the index is
written, so nothing unindexed ships in the bundle.

## Consequences

- The browser server image is the Playwright image, 3.6 GB unpacked as
  measured on Docker 29.9.3, plus 14 MB of driver package. It carries
  Firefox and WebKit too, which the runner does not use. CI pulls it on each
  run; a slimmer image is a later saving.
- The runner image carries the driver and Node: 135 MB measured by the spike,
  not the "about 50 MB" first assumed. It also carries Chromium 1248 (403 MB),
  plus 273 MB for the headless shell that headless launches use. The release image pins
  the revision; `install --only-shell` may save space and is untested.
- playwright-go downloads its driver from `registry.npmjs.org`, Node from
  `nodejs.org`, and Chromium and its ffmpeg from `cdn.playwright.dev` on first
  run. Images pre-install them; offline machines set `PLAYWRIGHT_DRIVER_PATH`
  and `PLAYWRIGHT_NODEJS_PATH`.
- On macOS the runner, and so the driver, run inside the release image, so
  a Mac needs no local Node or browser
  ([0015](0015-runner-in-a-container-on-macos.md)).
- Playwright's newer `page.screencast` API (since 1.59) can start and stop
  video mid-context. It is not needed while one context maps to one criterion.

## Sources

- Spike: [`spikes/durable-evidence/FINDINGS.md`](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md),
  2026-12-14.

- <https://github.com/playwright-community/playwright-go> v0.6401.0: `run.go`
  (`playwrightCliVersion = "1.64.1"`, driver download, environment overrides),
  `generated-structs.go` (`RecordVideo`), `generated-interfaces.go`.
- <https://github.com/microsoft/playwright> v1.66.0: `docs/src/api/params.md`
  (`recordVideo`, `recordHar`, `serviceWorkers`), `docs/src/videos.md`,
  `docs/src/api/class-video.md`, `docs/src/api/class-tracing.md`,
  `packages/playwright-core/src/server/videoRecorder.ts` (VP9).
- axe-core 4.14.1 README and `doc/API.md`: <https://github.com/dequelabs/axe-core>
