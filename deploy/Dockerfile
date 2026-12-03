# syntax=docker/dockerfile:1.7

# Vogo Server 生产镜像：一个二进制同时提供后台 /admin/、会员门户 / 和接口 /api/v1。
# 在仓库根目录构建（上下文必须是仓库根目录，本目录的 Dockerfile.dockerignore 决定上传哪些文件）：
#   docker build -f deploy/Dockerfile -t vogo-server:<版本> .
# 三个阶段：
#   1. frontend：pnpm 构建后台（base /admin/）和门户（base /）。
#   2. server：把两套 dist 放进 GoFrame 资源目录，gf pack 生成资源代码，校验两个入口页及其资源都已内嵌，再编译 Server。
#      步骤与 scripts/vogo/vogo.sh 的 build_server_with_frontend 一致，修改时两边同步。
#   3. 运行镜像：alpine + 单个二进制，非 root（uid 10001）运行，带健康检查。不含配置文件和任何密钥。

ARG NODE_VERSION=24.16.0
# 与 apps/server/go.mod 的 toolchain 保持一致。
ARG GO_VERSION=1.26.10
ARG ALPINE_VERSION=3.22

FROM node:${NODE_VERSION}-bookworm-slim AS frontend
# 与根 package.json 的 packageManager 一致。
ARG PNPM_VERSION=11.16.0
# CI=true：跳过 lefthook 安装等只在开发机需要的钩子。堆上限与根 package.json 的 build 脚本一致。
ENV CI=true \
    NODE_OPTIONS=--max-old-space-size=8192
RUN npm install -g "pnpm@${PNPM_VERSION}"
WORKDIR /src
COPY . .
RUN --mount=type=cache,id=vogo-pnpm-store,target=/pnpm/store \
    pnpm config set store-dir /pnpm/store \
    && pnpm install --frozen-lockfile
RUN pnpm --filter @vben/web-antd-vogo run build \
    && pnpm --filter @vben/portal run build \
    && test -s apps/web-antd-vogo/dist/index.html \
    && test -s apps/portal/dist/index.html

FROM golang:${GO_VERSION}-bookworm AS server
# 与 CI（.github/workflows/ci.yml）使用的 GoFrame CLI 版本一致。
ARG GF_VERSION=v2.10.0
ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=0 \
    GOPROXY=${GOPROXY}
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go install "github.com/gogf/gf/cmd/gf/v2@${GF_VERSION}"
WORKDIR /src/apps/server
# go.mod 用 replace 引用本地模块 ../agent/bundle。
COPY apps/agent/bundle/ /src/apps/agent/bundle/
COPY apps/server/go.mod apps/server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/server/ ./
COPY --from=frontend /src/apps/web-antd-vogo/dist /dist/admin
COPY --from=frontend /src/apps/portal/dist /dist/portal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eu; \
    mkdir -p /stage /out; \
    cp -R resource /stage/resource; \
    rm -rf /stage/resource/public/admin /stage/resource/public/portal; \
    mkdir -p /stage/resource/public/admin /stage/resource/public/portal; \
    cp -R /dist/admin/. /stage/resource/public/admin/; \
    cp -R /dist/portal/. /stage/resource/public/portal/; \
    gf pack /stage/resource /stage/zz_build_pack_data.go -n=packed; \
    mv -f /stage/zz_build_pack_data.go internal/packed/zz_build_pack_data.go; \
    VOGO_VERIFY_PACKED_FRONTEND=1 go test ./internal/packed -run TestEmbeddedProductFrontends -count=1; \
    go build -trimpath -ldflags "-s -w" -o /out/vogo-server .

FROM alpine:${ALPINE_VERSION}
ARG VOGO_VERSION=dev
LABEL org.opencontainers.image.title="vogo-server" \
      org.opencontainers.image.version="${VOGO_VERSION}"
# 上传目录 ./resource/upload 是数据库种子里本地存储的默认路径（相对工作目录 /app）；
# /app/storage/backups 是 config.yaml 的 tenant.backup.path。两者都由 compose 挂载宿主机目录。
RUN apk add --no-cache ca-certificates tzdata tini \
    && addgroup -S -g 10001 vogo \
    && adduser -S -D -H -u 10001 -G vogo vogo \
    && mkdir -p /app/config /app/resource/upload /app/storage/backups \
    && chown -R vogo:vogo /app/resource /app/storage
COPY --from=server --chmod=0555 /out/vogo-server /app/vogo-server
WORKDIR /app
USER 10001:10001
ENV GF_GMODE=product \
    GF_GCFG_PATH=/app/config \
    TZ=Asia/Shanghai
EXPOSE 8888
HEALTHCHECK --interval=15s --timeout=5s --start-period=60s --retries=3 \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8888/api/v1/health"]
ENTRYPOINT ["/sbin/tini", "--", "/app/vogo-server"]
