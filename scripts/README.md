# Vogo 统一构建与运行

`scripts/vogo.sh` 是 Server、`web-antd-vogo` 和 Agent 的单一入口。脚本只管理自己在
`.vogo/runtime/pids` 记录的进程，不扫描或终止其他 Vogo/Go/Node 进程。

## 命令

```bash
# 只打印解析后的构建、启动或停止动作，不修改文件和进程
./scripts/vogo.sh --dry-run build

# 构建 Server、前端，以及 apps/agent 下所有可执行 Go module
./scripts/vogo.sh build

# 构建后生成 dist/vogo/packages/vogo-<build-id>-<os>-<arch>.tar.gz
./scripts/vogo.sh package

# 启动已构建产物，并查看或停止脚本管理的进程
./scripts/vogo.sh run
./scripts/vogo.sh status
./scripts/vogo.sh stop
```

也可以使用根 `package.json` 中的快捷命令：`pnpm build:vogo`、
`pnpm package:vogo`、`pnpm run:vogo`、`pnpm status:vogo` 和
`pnpm stop:vogo`。

`build` 会执行以下工作：

1. 通过 `@vben/web-antd-vogo` 的现有 Vite 构建生成前端产物。
2. 将 `apps/server` 编译为 `dist/vogo/builds/<build-id>/server/vogo-server`。
3. 发现 `apps/agent/*/go.mod`。目录根存在 `main.go` 时，将其编译为
   `dist/vogo/builds/<build-id>/agents/vogo-agent-<目录名>`；`client`、`common`、
   `shared` 和 `pkg` 仅作为共享库，不会被当成 Agent 可执行程序。每个 Agent 的无密钥
   `config.example.yaml` 会复制到 `agents/config-examples/<目录名>.yaml`。
4. 写入 `VERSION` 和本运行说明，并将 `dist/vogo/current` 原子切换到最新构建的符号链接。
   每次构建使用新目录，因此不会把上一版本已经删除的静态资源或 Agent 混入新包。
   `package` 再将当前这次构建压缩为发布包；历史构建由部署侧按保留策略清理。

新 Agent 使用 `apps/agent/<agent-name>/go.mod` 和目录根 `main.go`，这样无需修改脚本
即可加入统一构建；`client`、`common`、`shared` 和 `pkg` 只作为共享模块。

## 运行配置和密钥边界

运行前至少准备：

```bash
export VOGO_SERVER_CONFIG=/absolute/path/to/server-config
export VOGO_AGENT_CONFIG_DIR=/absolute/path/to/agent-config
./scripts/vogo.sh run
```

- `VOGO_SERVER_CONFIG` 是包含 `config.yaml` 的 GoFrame 配置目录（`GF_GCFG_PATH` 只接受目录）。运行 Task Agent
  时，需要在该运行时配置中启用 `agentManager.enabled`，并提供 Agent 网关 Server 证书、
  Server 私钥和 `agentManager.encryption` 主密钥来源。客户端 CA 在 Agent 管理 UI 中按运行环境保存。
- `VOGO_AGENT_CONFIG_DIR` 中按 Agent 名称放置配置。例如
  `vogo-agent-task` 对应 `task.yaml`。首次启动前挂载 Server CA 与 UI 生成的
  可选的一次性 `enrollmentTokenFile`；Bearer Token、Client 证书和 Client 私钥由 Agent 自动接入后写入
  配置指定的私有文件，不能放入发布目录。启动任何进程前，脚本会对每个 Agent
  执行一次 `-health-check`，验证自动接入或现有 mTLS 配置、Token 文件及工作目录可写性。
  未挂载接入票据时节点会以 `pending` 注册，需要管理员批准；票据接入则直接可用。
  同一机器上的所有 Agent 配置应指向同一个 `machineIdFile`，每个 Agent 实例则必须使用
  独立的 `idFile` 和数据目录。
- 统一启动器拒绝继承 `VOGO_AGENT_BEARER_TOKEN`，避免同一环境中的 Server 与前端进程获得 Agent 明文凭证；统一运行必须使用每个 Agent 配置引用的独立 `bearerTokenFile`。
- `VOGO_FRONTEND_PORT` 可覆盖前端预览端口，默认 `4173`。
- `VOGO_RELEASE_DIR` 和 `VOGO_RUNTIME_DIR` 可覆盖构建与运行状态目录。

脚本自身不会生成 CA、证书、私钥或 Agent Token，也不会将
`apps/server/manifest/config` 和 Agent 私有配置复制到发布包。这是有意的安全边界：
CA、证书有效期和接入令牌由 Agent 管理 UI 负责；Task Agent 在本地生成私钥，Server 根据
CSR 自动签发证书并返回节点专属 Token。接入令牌和 Agent 生成的凭据仍必须由部署环境安全保存。
缺少 Server 或 Agent 运行配置时，
`run` 会在启动前失败并报告所需路径。

前端由 Vite Preview 监听 `127.0.0.1`，并使用 `apps/web-antd-vogo/vite.config.ts`
中的 Preview Proxy 将 `/api` 转发到本机 Server `127.0.0.1:8888`。对外发布时仍应由
Nginx、Ingress 或等价网关提供 TLS、静态文件服务和 `/api` 反向代理；该脚本不是生产进程守护器。生产环境应由
systemd、Kubernetes 或容器平台运行发布包中的各个独立二进制。

## 进程和日志

每个组件使用独立 PID 与日志文件：

```text
.vogo/runtime/
├── logs/
│   ├── server.log
│   ├── frontend.log
│   └── agent:task.log
└── pids/
    ├── server.pid
    ├── frontend.pid
    └── agent:task.pid
```

`stop` 会先核对 PID 对应命令仍是当前发布目录中的组件，再发送 `SIGTERM`，最多等待 30 秒，
让 Server 和 Agent 执行优雅退出；陈旧或被复用的 PID 只删除记录，不发送信号。超时后脚本
保留进程和 PID 文件，不会使用 `SIGKILL`。`run` 使用私有 umask 创建 PID 和日志，运行时目录
仍必须保持在版本库外。

## 脚本契约测试

```bash
bash scripts/tests/vogo_test.sh
```

测试通过 `--dry-run` 验证组件发现、构建、打包、启动、状态和停止契约，不会真正构建产物
或修改进程。
