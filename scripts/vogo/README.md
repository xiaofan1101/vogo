# Vogo 统一构建与调试

`scripts/vogo/vogo.sh` 是 Server、`web-antd-vogo` 和 Agent 的统一构建、启动与停止入口。脚本只管理自己在
`.vogo/runtime/pids` 记录的进程，不扫描或终止其他 Vogo/Go/Node 进程。默认启动为本地开发模式：
Server 使用 `gf run`，前端使用 `pnpm dev:antd-vogo` 并保留 Vite 热更新。`build` 和 `package`
才执行生产构建，将前端通过 GoFrame 资源打包到 Server 二进制中。

## 命令

```bash
# 只打印解析后的构建、启动或停止动作，不修改文件和进程
./scripts/vogo/vogo.sh --dry-run build

# 构建 Server、前端，以及内嵌固定配置/Server CA 的 Agent 基础模板
./scripts/vogo/vogo.sh build

# 构建后生成 dist/vogo/packages/vogo-<build-id>-<os>-<arch>.tar.gz
./scripts/vogo/vogo.sh package

# 开发模式：gf run Server + pnpm dev 前端 + 全部环境专属 Agent
./scripts/vogo/vogo.sh

# run 是兼容别名
./scripts/vogo/vogo.sh run

# 查看状态或停止上述全部进程
./scripts/vogo/vogo.sh status
./scripts/vogo/vogo.sh stop
```

也可以使用根 `package.json` 中的快捷命令：`pnpm build:vogo`、
`pnpm package:vogo`、`pnpm run:vogo`、`pnpm status:vogo` 和
`pnpm stop:vogo`。

`build` 会执行以下工作：

1. 通过 `@vben/web-antd-vogo` 的现有 Vite 构建生成 `/admin/` 前端产物。
2. 将前端临时放入标准 `resource/public/admin` 资源树，通过 GoFrame `gf pack` 生成临时
   `internal/packed` 资源代码，再编译为包含 Server 和前端的单一
   `dist/vogo/builds/<build-id>/server/vogo-server`。生成代码在编译完成或失败后都会清理，前端不再作为独立目录交付。
3. 发现 `apps/agent/*/go.mod`。目录根存在 `main.go` 时，使用 GoFrame `gf pack` 将
   `VOGO_AGENT_BASE_CONFIG` 指定的发布级固定配置和
   `VOGO_AGENT_SERVER_CA` 指定的公开 Server 根 CA 编入模板，再按
   `VOGO_AGENT_TARGETS` 交叉编译为 `agents/vogo-agent-<类型>-<os>-<arch>`。
   `bundle`、`client`、`common`、`shared` 和 `pkg` 等无 `main.go` 的模块不会成为可执行模板。
4. 写入 `VERSION` 和本运行说明，并将 `dist/vogo/current` 原子切换到最新构建的符号链接。
   每次构建使用新目录，因此不会把上一版本已经删除的静态资源或 Agent 混入新包。
   `package` 再将当前这次构建压缩为发布包；历史构建由部署侧按保留策略清理。

新 Agent 使用 `apps/agent/<agent-name>/go.mod` 和目录根 `main.go`，并提供同样的
GoFrame 资源入口，脚本即可发现；共享模块不会成为可执行模板。

无参数或 `run` 不依赖 `dist/vogo/current` 中的 Server 发布产物，可直接从源码启动前后端。
如果需要在本地 UI 下载 Agent，仍需要先通过 `build` 产生 Agent 基础模板，或用
`VOGO_AGENT_TEMPLATE_DIR` 指向已有模板目录。生产发布应显式设置
`VOGO_AGENT_BASE_CONFIG`、`VOGO_AGENT_SERVER_CA` 和 `VOGO_AGENT_TARGETS` 后执行 `build` 或 `package`。

## 生成 Agent mTLS PKI

首次部署可以使用独立脚本生成网关和 Agent 接入所需的两套信任根：

```bash
./scripts/generate-agent-pki.sh \
  --server-name scheduler.example.com \
  --dns agent-gateway.example.com \
  --ip 10.0.0.10
```

默认输出到版本库外的 `.vogo/pki`。已有文件不会被覆盖；确认需要整体重签时才使用
`--force`。可通过 `--out-dir` 指定私有目录，通过 `--ca-days` 和
`--server-days` 设置 1–3650 天的有效期。脚本生成：

- `server-fullchain.crt`、`server.key`：由平台管理员上传到“Agent 管理 / Agent 配置 /
  Gateway 服务端证书”；也可分别配置到 Server 的 `agentManager.tls.certFile/keyFile`
  作为数据库尚未配置证书时的部署回退。
- `server-ca.crt`：通过 `VOGO_AGENT_SERVER_CA` 在发布构建时直接编入 Agent 模板；
  固定基础配置中的 `server.tls.serverName` 必须匹配生成证书时设置的 DNS SAN。
- `agent-client-ca.crt`、`agent-client-ca.key`：在“Agent 管理 / Agent 配置 /
  证书 CA”中导入。CA 私钥写入后由 Server 加密保存，不会回显。
- `server-ca.key`：只用于重新签发网关证书，应离线或交由部署 Secret 管理，不提供给
  Server 运行进程或 Agent。

脚本不会生成 Agent 客户端叶子证书。Agent 首次接入时在本地生成私钥和 CSR，Server
按照租户、运行环境、机器和 Agent 身份自动签发节点证书。

## 构建、运行配置和密钥边界

生产构建前准备共享 Agent 资源；开发运行前只需准备 Server 配置：

```bash
export VOGO_AGENT_BASE_CONFIG=/absolute/path/to/immutable-agent-config.yaml
export VOGO_AGENT_SERVER_CA=/absolute/path/to/server-ca.crt
export VOGO_AGENT_TARGETS='linux/amd64 linux/arm64 windows/amd64 windows/arm64'
./scripts/vogo/vogo.sh build

export VOGO_SERVER_CONFIG=/absolute/path/to/server-config

# 将从管理端下载的本机平台 Agent 成品放到运行目录
mkdir -p .vogo/runtime/agents
install -m 0555 /path/to/downloaded/vogo-agent-* .vogo/runtime/agents/

# 开发模式启动 Server、Vite 前端和运行目录内的全部 Agent
./scripts/vogo/vogo.sh
```

本地调试未设置 `VOGO_SERVER_CONFIG` 时，默认读取 `apps/server/manifest/config`。生产环境必须显式指向外部运行配置目录。

- 固定基础配置只包含所有租户共享的 SaaS WSS 地址、Server Name、运行限制和本地相对路径；
  禁止包含 `tenantId`、运行环境、一次性票据、长期 Bearer Token 或 `caFile`。
- `VOGO_SERVER_CONFIG` 是包含 `config.yaml` 的 GoFrame 配置目录（`GF_GCFG_PATH` 只接受目录）。运行 Server
  时，需要在该运行时配置中启用 `agentManager.enabled` 并提供 `agentManager.encryption` 主密钥来源。
  管理 Server 可以在没有 Gateway 证书时先启动；平台管理员随后在 Agent 管理 UI 上传服务端
  Fullchain 和私钥并核对根指纹，客户端 CA 则按运行环境保存。文件证书仅作为启动回退。
- Server 通过 `VOGO_AGENT_TEMPLATE_DIR` 读取 Agent 基础模板；未设置时默认指向
  `dist/vogo/current/agents`。开发环境若尚未构建发布产物，前后端仍可启动，但下载 Agent 前必须补齐该模板目录。
  管理员在 UI 选择 Agent 配置、OS、架构和接入方式后，Server 在模板末尾追加
  `tenantId + environment + 可选一次性票据` 并下载。基础模板自身不能启动。
- 无参数执行脚本会用 `gf run apps/server/main.go` 启动 Server，用
  `pnpm dev:antd-vogo` 启动 Vite 前端。前端默认端口为 `5666`，`/api` 请求代理到本地 Server 的 `8888` 端口。
  随后脚本启动 `VOGO_AGENT_RUN_DIR` 中全部名称匹配 `vogo-agent-*` 且具有执行权限的成品 Agent。
  `VOGO_AGENT_RUN_DIR` 默认为 `.vogo/runtime/agents`。首次没有成品 Agent 时 Server 仍会启动并提示下载位置，
  从管理端下载后放入该目录，再执行 `stop` 和无参数启动即可纳入统一管理。
- 下载后的 Agent 不读取外部配置。机器 ID、Agent ID、Bearer Token、客户端证书和私钥由
  Agent 首次运行时生成并写入其本地数据目录。
- `VOGO_RELEASE_DIR` 和 `VOGO_RUNTIME_DIR` 可覆盖构建与运行状态目录。

统一构建与运行脚本 `scripts/vogo/vogo.sh` 不会隐式生成 CA、证书、私钥或 Agent Token，专用
`generate-agent-pki.sh` 只在管理员明确执行时生成初始化 PKI。发布包会包含公开 Server 根 CA
和无租户身份的 Agent 模板，但不会包含 Server 配置、CA 私钥、租户 ID、一次性票据、
Bearer Token 或客户端私钥。下载时选择“内置票据”的成品二进制属于敏感的短期交付物；
选择“人工审批”的成品二进制不含票据。默认 Server 配置目录或显式指定的
`VOGO_SERVER_CONFIG` 不存在时，开发启动会直接失败。

在 `build/package` 产生的发布二进制中，前端静态文件和 `/api/v1` 由同一个 Server 进程提供，
因此发布环境不依赖 Node、pnpm 或 Vite Preview。本地开发模式则保留独立 Vite 进程和热更新。
对外发布时仍应由 Nginx、Ingress 或等价网关提供 TLS 和反向代理；该脚本不是
生产进程守护器，生产环境应由 systemd、Kubernetes 或容器平台运行 Server 二进制。

## 进程和日志

统一启动器管理开发 Server、Vite 前端，以及运行目录中的全部环境专属 Agent：

```text
.vogo/runtime/
├── agents/
│   ├── vogo-agent-task-local
│   └── vogo-agent-<其他类型>-local
├── logs/
│   ├── server.log
│   ├── frontend.log
│   ├── agent-vogo-agent-task-local.log
│   └── agent-vogo-agent-<其他类型>-local.log
└── pids/
    ├── server.pid
    ├── frontend.pid
    ├── agent-vogo-agent-task-local.pid
    └── agent-vogo-agent-<其他类型>-local.pid
```

`stop` 会先停止全部 Agent，再停止前端，最后停止 Server。每个进程发送信号前都会核对 PID 对应命令仍是记录的可执行文件，
然后发送 `SIGTERM` 并最多等待 30 秒；陈旧或被复用的 PID 只删除记录，不发送信号。超时后脚本
保留进程和 PID 文件，不会使用 `SIGKILL`。`run` 使用私有 umask 创建 PID 和日志，运行时目录
仍必须保持在版本库外。

## 脚本契约测试

```bash
bash scripts/tests/vogo_test.sh
bash scripts/tests/generate_agent_pki_test.sh
```

第一项测试通过 `--dry-run` 验证组件发现、构建、打包、启动、状态和停止契约，不会真正
构建产物或修改进程。第二项会在临时目录生成短期测试证书，验证证书链、SAN、用途、权限、
防覆盖和参数边界，退出时删除全部测试密钥。
