# Global ARGs: single source of truth for base image versions
# renovate: datasource=docker depName=docker.io/library/golang
ARG go_version=1.27
# renovate: datasource=docker depName=docker.io/library/alpine
ARG alpine_version=3.25
# renovate: datasource=docker depName=docker.io/restic/restic
ARG restic_version=0.20.0
# renovate: datasource=docker depName=docker.io/library/docker
ARG docker_cli_version=29.10.2

# Stage 0a: Source the pinned restic binary
FROM docker.io/restic/restic:${restic_version} AS restic

# Stage 0b: Source the pinned Docker CLI binary (and the compose plugin)
FROM docker.io/library/docker:${docker_cli_version}-cli AS docker-cli

# Stage 1: Test image. Debian-based for CGO (required by -race detector).
# Runs as root: needs Docker socket + /var/lib/docker/volumes access.
FROM docker.io/library/golang:${go_version} AS test

# Copy restic + docker CLI + docker compose plugin from the pinned upstreams
COPY --from=restic --link /usr/bin/restic /usr/bin/restic
COPY --from=docker-cli --link /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker-cli --link /usr/local/libexec/docker/cli-plugins/ /usr/local/libexec/docker/cli-plugins/

# renovate: datasource=go depName=gotest.tools/gotestsum
ARG gotestsum_version=v1.13.0

RUN go install gotest.tools/gotestsum@${gotestsum_version} && \
    gotestsum --version && \
    docker --version && \
    docker compose version

# Stage 2: Build the conba binary
FROM docker.io/library/golang:${go_version} AS builder

ARG app_version=edge
ARG build_commit_sha=unknown
ARG restic_version

WORKDIR /build

COPY --link go.mod go.sum ./
RUN go mod download && go mod verify

COPY --link . .
RUN CGO_ENABLED=0 go build -buildvcs=false \
    -ldflags "-X github.com/lazybytez/conba/internal/build.Version=${app_version} -X github.com/lazybytez/conba/internal/build.CommitSHA=${build_commit_sha} -X github.com/lazybytez/conba/internal/build.RecommendedResticVersion=${restic_version}" \
    -o /build/conba ./cmd/conba

# Stage 3: Minimal runtime image
# Runs as root: conba needs access to the Docker socket (root:docker 660)
# and /var/lib/docker/volumes (root-owned) to snapshot container volumes.
FROM docker.io/library/alpine:${alpine_version} AS base

RUN apk add --no-cache tini && \
    rm -rf /var/cache/apk/* /tmp/*

WORKDIR /app

COPY --from=builder --link --chmod=755 /build/conba ./conba
COPY --from=restic --link --chmod=755 /usr/bin/restic /usr/local/bin/restic

LABEL org.opencontainers.image.title="conba"
LABEL org.opencontainers.image.description="A simple restic-based container volume backup tool"
LABEL org.opencontainers.image.vendor="Lazy Bytez"
LABEL org.opencontainers.image.source="https://github.com/lazybytez/conba"
LABEL org.opencontainers.image.licenses="MIT"

ENV RESTIC_CACHE_DIR=/var/cache/restic

ENTRYPOINT ["/sbin/tini", "--", "/app/conba"]
