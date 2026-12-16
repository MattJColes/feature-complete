# syntax=docker/dockerfile:1.7
#
# The release image ghcr.io/mattjcoles/feature-complete (MVP task 24). It
# holds fcx and fc-runner, ffmpeg, git, the docker CLI with its compose and
# buildx plugins, and playwright-go's driver: Playwright 1.64.1 and Node
# 24.21.0. axe-core is embedded in fc-runner. The browser itself, Chromium
# 1248, runs from the Playwright server image pinned in
# internal/core/buildinfo, so this image does not carry it.
#
# Everything is pinned by digest or checksum and fetched at build time. A
# run downloads nothing: PLAYWRIGHT_DRIVER_PATH points at the driver, and
# `fc-runner driver` checks it while the image builds.
#
# GoReleaser (dockers_v2) puts each platform's binaries at
# $TARGETPLATFORM/fcx and $TARGETPLATFORM/fc-runner in the build context.
# tests/image_docker_test.go builds the same layout for linux/amd64.

# Node for the driver. playwright-go v0.6401.0 pins Node 24.21.0.
FROM node:24.21.0-bookworm-slim@sha256:d6aa754f16b3197301076f047b5def2f02ea1dbbc2ca920407d46d7ec7f87b20 AS node

# Static docker CLI, compose and buildx, for fc-runner's sandbox.
FROM docker:29.10.2-cli@sha256:7033d6e9290fd5ef08d3844decb87257ec87670a62865d5be57f8fa10bbb3a08 AS docker

# The driver's Playwright package, checked against the npm registry's
# published sha512 integrity (the sha256 below is of the same file).
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS driver
ADD --checksum=sha256:3af03703c967c95037454f2283f709d53ce804a4776d4219d319f5bbcc2a0185 \
    https://registry.npmjs.org/playwright-core/-/playwright-core-1.64.1.tgz /tmp/playwright-core.tgz
RUN mkdir -p /opt/playwright-driver \
 && tar -xzf /tmp/playwright-core.tgz -C /opt/playwright-driver \
 && test -f /opt/playwright-driver/package/cli.js
COPY --from=node /usr/local/bin/node /opt/playwright-driver/node

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
ARG TARGETPLATFORM
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates ffmpeg git \
 && rm -rf /var/lib/apt/lists/*
COPY --from=docker /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
COPY --from=docker /usr/local/libexec/docker/cli-plugins/docker-buildx /usr/local/libexec/docker/cli-plugins/docker-buildx
COPY --from=driver /opt/playwright-driver /opt/playwright-driver
COPY $TARGETPLATFORM/fcx $TARGETPLATFORM/fc-runner /usr/local/bin/
ENV PLAYWRIGHT_DRIVER_PATH=/opt/playwright-driver
# Checks the driver is the version playwright-go wants and applies
# playwright-go's patch to it now, so the driver folder is never written at
# run time. The registry and mirror point nowhere, so a driver that would
# need a download fails the build instead of fetching one.
RUN PLAYWRIGHT_GO_NPM_REGISTRY=http://127.0.0.1:9 NODE_MIRROR=http://127.0.0.1:9 fc-runner driver \
 && fcx version && fc-runner version \
 && ffmpeg -hide_banner -encoders 2>/dev/null | grep -q libx264 \
 && docker compose version && docker buildx version
# A non-root user. To use the host's Docker, add the socket's group with
# `--group-add`.
RUN useradd --uid 65532 --create-home --shell /usr/sbin/nologin fcx
USER 65532
WORKDIR /repo
ENTRYPOINT ["fcx"]
