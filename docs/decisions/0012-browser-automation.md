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

Use `github.com/playwright-community/playwright-go` v0.6401.0, which pins
Playwright driver 1.64.1 and Node 24.21.0 (`run.go`). Playwright's latest
release on 2026-12-14 is 1.66.0; the driver version follows playwright-go.

**Where the browser runs.** The browser must reach the app on the sandbox's
internal network and nothing else. In CI and in the container image, a
Playwright server container (`playwright run-server`, same version as the
driver) joins the internal network, and `fc-runner` connects with
`BrowserType.Connect`. The target lock in code
([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)) is the second
layer. A local run on Linux may launch the browser on the host instead, since
the host can reach container addresses on an internal bridge. That shortcut
is what the spike uses.

**Recording.** Per criterion attempt, one browser context with:

- `RecordVideo{Dir, Size}`: WebM with VP9, saved when the context closes.
  Over a remote connection `Video.Path()` throws, so the runner uses
  `Video.SaveAs()`.
- `Tracing.Start{Screenshots, Snapshots, Sources}` and `Tracing.Stop{Path}`
  for `trace.zip`.
- `RecordHarPath` with `RecordHarContent: attach`, `RecordHarMode: full`,
  saved when the context closes.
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

## Consequences

- The runner image carries Node and the Playwright driver (about 50 MB, per
  the playwright-go README) plus Chromium. The release image pins both.
- playwright-go downloads its driver from `registry.npmjs.org` and Node from
  `nodejs.org` on first run. Images pre-install it; offline machines set
  `PLAYWRIGHT_DRIVER_PATH` and `PLAYWRIGHT_NODEJS_PATH`.
- Playwright's newer `page.screencast` API (since 1.59) can start and stop
  video mid-context. It is not needed while one context maps to one criterion.

## Sources

- <https://github.com/playwright-community/playwright-go> v0.6401.0: `run.go`
  (`playwrightCliVersion = "1.64.1"`, driver download, environment overrides),
  `generated-structs.go` (`RecordVideo`), `generated-interfaces.go`.
- <https://github.com/microsoft/playwright> v1.66.0: `docs/src/api/params.md`
  (`recordVideo`, `recordHar`, `serviceWorkers`), `docs/src/videos.md`,
  `docs/src/api/class-video.md`, `docs/src/api/class-tracing.md`,
  `packages/playwright-core/src/server/videoRecorder.ts` (VP9).
- axe-core 4.14.1 README and `doc/API.md`: <https://github.com/dequelabs/axe-core>
