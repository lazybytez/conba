# The system of the runtime image: alpine or debian
ARG flavor=alpine

# Stage 0a: Source the pinned restic binary
FROM docker.io/restic/restic:0.20.0 AS restic

# The restic image does not contain the licenses of restic and its libraries.
# go-licenses does not recognize two of them. The build tags are those of the
# restic image.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27 AS restic-licenses

ARG go_licenses_version
RUN go install github.com/google/go-licenses/v2@${go_licenses_version}

ARG restic_version
ARG TARGETARCH
ADD https://github.com/restic/restic.git#v${restic_version} /restic
WORKDIR /restic
RUN export CGO_ENABLED=0 GOARCH=${TARGETARCH} GOFLAGS=-tags=selfupdate,disable_grpc_modules && \
    go-licenses save ./cmd/restic --save_path=/licenses \
        --ignore github.com/Backblaze/blazer --ignore github.com/anacrolix/fuse && \
    for module in github.com/Backblaze/blazer github.com/anacrolix/fuse; do \
        install -D -m 644 "$(go list -m -f '{{.Dir}}' $module)/LICENSE" /licenses/$module/LICENSE || exit 1; \
    done && \
    install -D -m 644 "$(go env GOROOT)/LICENSE" /licenses/go/LICENSE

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

# Stage 2a: Alpine with the license texts that its packages do not contain
FROM docker.io/library/alpine:3.25 AS license-texts

RUN apk add --no-cache spdx-licenses-text

FROM docker.io/library/alpine:3.25 AS runtime-alpine

# restic needs the SSH client for SFTP repositories.
RUN apk add --no-cache openssh-client-default tini && \
    rm -rf /var/cache/apk/* /tmp/*

COPY --from=license-texts --link \
    /usr/share/spdx/text/Apache-2.0.txt \
    /usr/share/spdx/text/GPL-2.0-only.txt \
    /usr/share/spdx/text/MPL-2.0.txt \
    /usr/share/spdx/text/Zlib.txt \
    /usr/share/licenses/alpine/

# Stage 2b: Debian
FROM docker.io/library/debian:13-slim AS runtime-debian

# restic needs the SSH client for SFTP repositories.
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates openssh-client tini && \
    rm -rf /var/lib/apt/lists/* /var/cache/apt/* /var/log/apt /var/log/dpkg.log

# Stage 3: Minimal runtime image. GoReleaser builds it and adds the conba binary.
# Runs as root: conba needs access to the Docker socket (root:docker 660)
# and /var/lib/docker/volumes (root-owned) to snapshot container volumes.
FROM runtime-${flavor} AS base

ARG TARGETPLATFORM

WORKDIR /app

COPY --link --chmod=755 ${TARGETPLATFORM}/conba ./conba
COPY --from=restic --link --chmod=755 /usr/bin/restic /usr/local/bin/restic
COPY --link licenses /usr/share/licenses/conba
COPY --from=restic-licenses --link /licenses /usr/share/licenses/restic

LABEL org.opencontainers.image.title="conba"
LABEL org.opencontainers.image.description="A simple restic-based container volume backup tool"
LABEL org.opencontainers.image.vendor="Lazy Bytez"
LABEL org.opencontainers.image.source="https://github.com/lazybytez/conba"
LABEL org.opencontainers.image.licenses="MIT"

ENV RESTIC_CACHE_DIR=/var/cache/restic

ENTRYPOINT ["tini", "--", "/app/conba"]
