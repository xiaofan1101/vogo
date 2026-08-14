# syntax=docker/dockerfile:1.7

FROM --platform=${BUILDPLATFORM} golang:1.24-alpine AS builder

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

WORKDIR /src
COPY client ./client
COPY task ./task
WORKDIR /src/task
RUN --mount=type=cache,target=/go/pkg/mod go mod download
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/vogo-agent-task .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata tini bash python3 nodejs php84 \
    && addgroup -S -g 10001 agent \
    && adduser -S -D -H -u 10001 -G agent agent \
    && mkdir -p /app/data/task/workspace /etc/vogo-agent \
    && chown -R agent:agent /app/data /etc/vogo-agent

COPY --from=builder /out/vogo-agent-task /app/vogo-agent-task

USER agent
WORKDIR /app

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/app/vogo-agent-task", "-config", "/etc/vogo-agent/config.yaml", "-health-check"]

ENTRYPOINT ["/sbin/tini", "--", "/app/vogo-agent-task"]
CMD ["-config", "/etc/vogo-agent/config.yaml"]
