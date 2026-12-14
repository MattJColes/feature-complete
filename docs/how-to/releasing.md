---
description: Maintainer guide to releasing feature-complete with conventional commits, release-please, GoReleaser, GHCR, the Action tag and Homebrew.
---

# Releasing

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer cutting a release. At the end a new
`vX.Y.Z` is tagged. Both binaries are on GitHub Releases with checksums and
attestations, the image is on GHCR, the Action's major tag points at the
release, and the Homebrew formula is updated. The pipeline is copied from
lgtmaybe's, with GoReleaser in place of PyPI
([ADR 0010](../decisions/0010-go-for-both-binaries.md)).

## Before You Start

- Write access to the repo and to `MattJColes/homebrew-tap`.
- Merged changes on `main` with conventional commit messages.
- TODO(task-24): any secret or token the Homebrew job needs, and where it
  is stored.

## Steps

1. **Write conventional commits.** Every commit and pull request title
   starts with a type, such as `feat`, `fix`, `docs`, `spec`, `chore`, `ci`
   or `deps`. `commitlint.yml` checks them on pull requests, and
   `commitlint.config.cjs` lists every type it allows. release-please reads
   them to choose the next version. Only `feat`, `fix` and `perf` commits,
   or a breaking change, open a release; a `feat` proposes a minor bump.

2. **Review the release pull request.** release-please keeps one release
   pull request open from the commits on `main`. It bumps the version and
   updates `CHANGELOG.md`. Check the changelog reads well.

3. **Try the build first.** GoReleaser can build every target without
   publishing:

    ```bash
    goreleaser release --snapshot --clean
    ```

    CI runs the same snapshot build. TODO(task-24): where the config lives
    and what the snapshot leaves in `dist/`.

4. **Merge the release pull request.** That is the release.
   `release-please.yml` tags `vX.Y.Z` and creates the GitHub release. Today
   a release is a tag and notes only. TODO(task-24): the publish jobs that
   run in the same workflow, through `release.yml`.

5. **Check the binaries.** GoReleaser builds `fc` and `fc-runner` for Linux,
   macOS and Windows on amd64 and arm64, with `CGO_ENABLED=0`. Each archive
   has a SHA-256 checksum and a build provenance attestation:

    ```bash
    gh attestation verify <archive> --repo MattJColes/feature-complete
    ```

6. **Check the image.** `ghcr.io/mattjcoles/feature-complete` is built for
   linux/amd64 and linux/arm64 and tagged `X.Y.Z`, `X` and `latest`. It
   carries both binaries, ffmpeg, the pinned Playwright driver and Node,
   Chromium 1248 and axe-core. A run with it downloads nothing from npm or
   nodejs.org. TODO(task-24): the image smoke test and how to read its
   result.

7. **Check the Action tag.** The composite Action's major tag moves to the
   new release. After v1.4.0, `MattJColes/feature-complete@v1` points at it.
   TODO(task-24): which workflow moves the tag.

8. **Check Homebrew.** `homebrew.yml` builds the formula from the release
   archives and installs it as a gate. If `brew install` fails, the tap is
   not updated and the workflow fails. TODO(task-24): how to re-run it by
   hand after a fix.

## Check It Worked

- The GitHub release has archives for all six platform pairs, plus
  checksums.
- `gh attestation verify` passes on a downloaded archive.
- `docker pull ghcr.io/mattjcoles/feature-complete:X.Y.Z` works.
- `fc version` from each channel prints the new version.
- TODO(phase-3): how the GitLab CI template is published for each release.

## Related

- [Install the CLI](install-the-cli.md)
- [Changelog](../changelog.md)
- [Distribution spec](https://github.com/MattJColes/feature-complete/blob/main/openspec/specs/distribution/spec.md)
- [Write the docs](write-docs.md)
