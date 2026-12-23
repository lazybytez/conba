# Stage 0a: Source the pinned restic binary
FROM docker.io/restic/restic:0.20.0 AS restic

# The binary of the build platform reports the version, so that no emulation is
# needed. The build fails when the output does not contain a version.
FROM --platform=$BUILDPLATFORM docker.io/restic/restic:0.20.0 AS restic-version

RUN restic version | sed -n 's|^restic \([0-9]*\.[0-9]*\.[0-9]*\) .*|\1|p' > /restic-version && \
    grep -q . /restic-version

# Stage 0b: Source the pinned Docker CLI binary (and the compose plugin)
FROM docker.io/library/docker:29.10.2-cli AS docker-cli

# Stage 1: Test image. Debian-based for CGO (required by -race detector).
# Runs as root: needs Docker socket + /var/lib/docker/volumes access.
FROM docker.io/library/golang:1.27 AS test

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
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27 AS builder

ARG app_version=edge
ARG build_commit_sha=unknown
ARG TARGETOS
ARG TARGETARCH

WORKDIR /build

COPY --link go.mod go.sum ./
RUN go mod download && go mod verify

COPY --link . .
COPY --from=restic-version /restic-version /restic-version
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -buildvcs=false \
    -ldflags "-X github.com/lazybytez/conba/internal/build.Version=${app_version} -X github.com/lazybytez/conba/internal/build.CommitSHA=${build_commit_sha} -X github.com/lazybytez/conba/internal/build.RecommendedResticVersion=$(cat /restic-version)" \
    -o /build/conba ./cmd/conba

# Stage 3: Minimal runtime image
# Runs as root: conba needs access to the Docker socket (root:docker 660)
# and /var/lib/docker/volumes (root-owned) to snapshot container volumes.
FROM docker.io/library/alpine:3.25 AS base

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
