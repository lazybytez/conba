# Stage 0a: Source the pinned restic binary
FROM docker.io/restic/restic:0.20.0 AS restic

# The restic image does not contain the licenses of restic and its libraries.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27 AS restic-licenses

COPY --link devops/licenses/go.sh /go.sh
COPY --from=restic --link /usr/bin/restic /restic

ARG restic_version
RUN sh /go.sh /restic /licenses/restic.txt "github.com/restic/restic@v${restic_version}"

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

# Stage 2: Minimal runtime image. GoReleaser builds it and adds the conba binary.
# Runs as root: conba needs access to the Docker socket (root:docker 660)
# and /var/lib/docker/volumes (root-owned) to snapshot container volumes.
FROM docker.io/library/alpine:3.25 AS packages

RUN apk add --no-cache tini && \
    rm -rf /var/cache/apk/* /tmp/*

FROM packages AS alpine-licenses

COPY --link devops/licenses/alpine.sh /alpine.sh
RUN sh /alpine.sh /licenses/alpine.txt

FROM packages AS base

ARG TARGETPLATFORM
ARG TARGETARCH

WORKDIR /app

COPY --link --chmod=755 ${TARGETPLATFORM}/conba ./conba
COPY --from=restic --link --chmod=755 /usr/bin/restic /usr/local/bin/restic
COPY --link LICENSE /usr/share/licenses/conba/LICENSE
COPY --link dist/licenses/${TARGETARCH}.txt /usr/share/licenses/third-party/conba.txt
COPY --from=restic-licenses --link /licenses/ /usr/share/licenses/third-party/
COPY --from=alpine-licenses --link /licenses/ /usr/share/licenses/third-party/

LABEL org.opencontainers.image.title="conba"
LABEL org.opencontainers.image.description="A simple restic-based container volume backup tool"
LABEL org.opencontainers.image.vendor="Lazy Bytez"
LABEL org.opencontainers.image.source="https://github.com/lazybytez/conba"
LABEL org.opencontainers.image.licenses="MIT"

ENV RESTIC_CACHE_DIR=/var/cache/restic

ENTRYPOINT ["/sbin/tini", "--", "/app/conba"]
