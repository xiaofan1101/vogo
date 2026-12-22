# syntax=docker/dockerfile:1.7

# Build this image with an environment-specific binary downloaded from
# Agent Center. The input binary already contains the immutable SaaS
# gateway/Server CA resources and its tenant bootstrap footer; this image never
# compiles or mutates it.

FROM alpine:3.22

ARG AGENT_BINARY=vogo-agent-task

# python3 runs the built-in Python scripts (/usr/bin/python3, scripts.python.interpreter).
RUN apk add --no-cache ca-certificates tzdata tini python3 \
    && addgroup -S -g 10001 agent \
    && adduser -S -D -H -u 10001 -G agent agent \
    && mkdir -p /data/vogo/agent \
    && chown -R agent:agent /data/vogo/agent

COPY --chmod=0555 ${AGENT_BINARY} /app/vogo-agent-task

USER agent
WORKDIR /app

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/app/vogo-agent-task", "-health-check"]

ENTRYPOINT ["/sbin/tini", "--", "/app/vogo-agent-task"]
