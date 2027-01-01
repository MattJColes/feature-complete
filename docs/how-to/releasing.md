---
description: Maintainer guide to releasing feature-complete with conventional commits, release-please, GoReleaser, GHCR, the Action tag and Homebrew.
---

# Releasing

**Goal.** This page is for a maintainer cutting a release. At the end a new
`vX.Y.Z` is tagged. Both binaries are on GitHub Releases with checksums and
attestations, the image is on GHCR with its own attestation, and the
Homebrew cask is in the tap. The pipeline is copied from
lgtmaybe's, with GoReleaser in place of PyPI
([ADR 0010](../decisions/0010-go-for-both-binaries.md)).

## Before You Start

- Write access to the repo.
- Merged changes on `main` with conventional commit messages.
- A private GitHub App installed only on this repo. Give it read and write
  access to contents, issues and pull requests. Save its client ID in the
  Actions variable `RELEASE_PLEASE_APP_CLIENT_ID` and its private key in
  the Actions secret `RELEASE_PLEASE_APP_PRIVATE_KEY`. The workflow uses a
  short-lived App token so CI starts when release-please updates a pull request.
- The repo secret `HOMEBREW_TAP_TOKEN`. It is a fine-grained token with
  only `Contents: Read and write` on `MattJColes/homebrew-tap`, the tap
  lgtmaybe uses too. The publish job uses its own `GITHUB_TOKEN` to
  upload to the release and push to GHCR.

## Steps

1. **Write conventional commits.** Every commit and pull request title
   starts with a type, such as `feat`, `fix`, `docs`, `spec`, `chore`, `ci`
   or `deps`. `commitlint.yml` checks them on pull requests, and
   `commitlint.config.cjs` lists every type it allows. release-please reads
   them to choose the next version. Only `feat`, `fix` and `perf` commits,
   or a breaking change, open a release; a `feat` proposes a minor bump.
   The first release is `v0.1.0`, set by `initial-version` in
   `release-please-config.json`; without it release-please starts at
   `1.0.0`.

2. **Review the release pull request.** release-please keeps one release
   pull request open from the commits on `main`. It bumps the version and
   updates `CHANGELOG.md`. Check the changelog reads well.

3. **Try the build first.** The GoReleaser config is `.goreleaser.yaml`.
   GoReleaser can build every target without publishing. Use v2.20.6, the
   version the workflows pin:

    ```bash
    goreleaser check
    goreleaser release --snapshot --clean --skip=docker
    ```

    The snapshot leaves in `dist/` a folder per binary and target, the six
    archives, `checksums.txt` and `homebrew/Casks/feature-complete.rb`. CI's
    `release-snapshot` job runs the same two commands on every pull request
    and checks all twelve binaries were built. `--skip=docker` leaves out
    the image, because its arm64 half needs QEMU; CI builds and runs the
    image in a separate test (step 6).

4. **Merge the release pull request.** That is the release.
   `release-please.yml` tags `vX.Y.Z` and creates the GitHub release. Its
   `release` job then calls `release.yml` with the tag, which:
    - runs `goreleaser release --clean`, which uploads the archives and
      `checksums.txt` to the release and pushes the image;
    - attests `checksums.txt`, which covers every archive, and the image by
      its digest;
    - keeps the generated Homebrew cask as the `homebrew-cask` artifact;
    - then, on macOS, installs that cask from a local copy of the tap and
      checks `fcx version` and `fc-runner version` print the release. Only
      then does it push `Casks/feature-complete.rb` to the tap. A cask that
      does not install never reaches users.

    If the build job fails, run `release.yml` from `main` in the Actions
    tab. Retry only the latest stable tag across all major versions.
    Each job checks that the tag points to a commit on `main` and matches
    its version file. A branch with the same name blocks the retry.
    The build uses the tagged files, so a code fix needs a new release.
    GoReleaser keeps the existing release and its notes.

5. **Check the binaries.** GoReleaser builds `fcx` and `fc-runner` for Linux,
   macOS and Windows on amd64 and arm64, with `CGO_ENABLED=0` and the
   version linked in. Check an archive against its attestation:

    ```bash
    gh attestation verify <archive> --repo MattJColes/feature-complete
    ```

6. **Check the image.** `ghcr.io/mattjcoles/feature-complete` is built for
   linux/amd64 and linux/arm64 and tagged `X.Y.Z`, `X` and `latest`. It
   carries both binaries, ffmpeg, git, the docker CLI and the pinned
   Playwright driver and Node. axe-core is built into `fc-runner`, and
   Chromium 1248 runs from the Playwright server image, not this one. Every
   pull request runs the image tests, `tests/image_docker_test.go`, in the
   `go` job. Each builds the image for the runner's own architecture from
   the repo's `Dockerfile`.
    - The smoke test runs `fcx doctor --no-boot` on the invoices test app
      inside the image, on an internal network whose only other member is a
      proxy that refuses and logs every request. It passes when doctor
      passes and the proxy saw nothing.
    - As a control, it runs a runner with its driver missing and checks the
      proxy logged the download it tried from npm.
    - The boot test runs `fcx doctor` in the image, with the Docker socket
      and a git repo of the invoices app mounted at its host path. It
      passes when the boot, login and photos pass. A probe from the app
      container must find no open port on the runner's container, and no
      sandbox container or network may be left.

    `tests/container_docker_test.go` then runs `fcx verify` and `fcx
    doctor` on the host with `FC_RUNNER=container`, so `fc-runner` runs in
    the image as it does on a Mac. GitHub's macOS runners have no Docker,
    so this Linux job is where the Mac path is tested.

    A failure reading "the image asked the network for something" prints
    the proxy's log, which names the host the image tried to reach.

7. **Check the Action tag.** Release-please creates the exact `vX.Y.Z`
   tag. After the image is published and attested, the workflow checks
   that the tag matches the release commit. It moves the matching major
   tag, such as `v0`, only for the latest release in that series. Check
   both tags with `git ls-remote --tags origin`.

8. **Check the Homebrew cask.** The `homebrew` job in `release.yml` pushes
   it. If that job fails because `HOMEBREW_TAP_TOKEN` is missing or has
   expired, set a new one. For the latest stable release, open the
   release-please run and choose
   **Re-run failed jobs**, so only the `homebrew` job runs again. Do not run
   `release.yml` by hand with the same tag: that runs GoReleaser again and
   pushes the image again. To check the cask as a user would:

    ```bash
    brew install --cask MattJColes/tap/feature-complete
    ```

## Check It Worked

- The GitHub release has archives for all six platform pairs, plus
  checksums.
- `gh attestation verify` passes on a downloaded archive.
- `docker pull ghcr.io/mattjcoles/feature-complete:X.Y.Z` works.
- `fcx version` from each channel prints the new version.
- The [GitLab pipeline template](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml) works with the new image, per [Verify merge requests in GitLab](verify-merge-requests-in-gitlab.md).

## Related

- [Install the CLI](install-the-cli.md)
- [Changelog](../changelog.md)
- [Distribution spec](https://github.com/MattJColes/feature-complete/blob/main/openspec/specs/distribution/spec.md)
- [Write the docs](write-docs.md)
