---
description: How fc-runner drives a browser from Go with playwright-go, where the browser runs, and how recordings become MP4, GIF, trace and HAR evidence.
---

# 0012: Browser Automation With playwright-go

- **Status:** accepted; checked by the [spike](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md)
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
internal network and nothing else. In CI and in the container image, a
Playwright server container (`playwright run-server`, same version as the
driver) joins the internal network, and `fc-runner` connects with
`BrowserType.Connect`. The target lock in code
([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)) is the second
layer. A local run on Linux may launch the browser on the host instead, since
the host can reach container addresses on an internal bridge. The spike
confirmed that on Docker 29.9.3 and Linux 6.18, and used the shortcut; the
server container and `Connect` path is still untested. Chromium always gets
`--no-proxy-server`, and the HTTP tool uses a client with no proxy, so
sandbox traffic never goes through a host's `HTTPS_PROXY`.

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

**Transcoding.** ffmpeg (the copy Playwright installs, or the image's own)
turns the WebM into:

- MP4: `-c:v libx264 -pix_fmt yuv420p -movflags +faststart`, so it plays
  inline on GitHub and GitLab;
- a GIF preview: two-pass palette, 10 fps, 640 px wide, cut until under the
  5 MB cap;
- an animated WebP preview when the GIF cannot get under the cap.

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

- The runner image carries the driver and Node: 135 MB measured by the spike,
  not the "about 50 MB" first assumed. It also carries Chromium 1248 (403 MB),
  plus 273 MB for the headless shell that headless launches use. The release image pins
  the revision; `install --only-shell` may save space and is untested.
- playwright-go downloads its driver from `registry.npmjs.org`, Node from
  `nodejs.org`, and Chromium and its ffmpeg from `cdn.playwright.dev` on first
  run. Images pre-install them; offline machines set `PLAYWRIGHT_DRIVER_PATH`
  and `PLAYWRIGHT_NODEJS_PATH`.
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
