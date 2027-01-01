ARG BASE_IMAGE_REGISTRY=cgr.dev
ARG ALPINE_VERSION=3.24
ARG BUILDPLATFORM
FROM --platform=$BUILDPLATFORM $BASE_IMAGE_REGISTRY/chainguard/go:latest AS builder
ARG TARGETARCH

WORKDIR /workspace
COPY go.mod go.sum ./
COPY core/pkg/consts/ core/pkg/consts/
COPY core/pkg/env/ core/pkg/env/
COPY pkg/logging/ pkg/logging/
COPY sandbox/guest/cmd/ sandbox/guest/cmd/

RUN --mount=type=cache,target=/root/go/pkg/mod,rw \
    --mount=type=cache,target=/root/.cache/go-build,rw \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -mod=readonly -trimpath -o /kagent-sandbox-guest ./sandbox/guest/cmd

FROM alpine:${ALPINE_VERSION}

# BusyBox's lsof ignores its options and lists every process, so an agent's
# `kill $(lsof -t -i:PORT)` would stop the runtime too.
# apk retries a transient mirror error; a missing package still fails on the third attempt.
RUN for attempt in 1 2 3; do \
        apk upgrade --no-cache && apk add --no-cache bash ca-certificates git lsof && break; \
        status=$?; [ "$attempt" -lt 3 ] || exit "$status"; \
        echo "apk failed (attempt $attempt of 3), retrying in 5s" >&2; sleep 5; \
    done && \
    mkdir -p /data/workspace /data/guest-logs && \
    chown -R 65532:65532 /data

COPY --from=builder /kagent-sandbox-guest /usr/local/bin/kagent-sandbox-guest
# The guest creates its workspace after the durable /data volume is mounted.
WORKDIR /data
USER 65532:65532
EXPOSE 80

ARG VERSION
LABEL org.opencontainers.image.source=https://github.com/kagent-dev/kagent
LABEL org.opencontainers.image.description="Process and file guest for standalone kagent sandboxes."
LABEL org.opencontainers.image.version="$VERSION"

ENTRYPOINT ["/usr/local/bin/kagent-sandbox-guest"]
CMD ["--listen=:80", "--workspace=/data/workspace", "--log-dir=/data/guest-logs"]
