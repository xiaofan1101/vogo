# Vogo 统一构建与调试

`scripts/vogo/vogo.sh` 是 Server、后台 `web-antd-vogo`、会员门户 `portal` 和 Agent 的统一构建、启动与停止入口。脚本只管理自己在
`.dev/runtime/pids` 记录的进程，不扫描或终止其他 Vogo/Go/Node 进程。无参数或 `run`
会重新编译后台和门户，通过 GoFrame 将静态资源嵌入编译后的 Server，同时编译当前平台的全部可执行 Agent。
全部编译成功后，自动停止正在运行的托管 Agent 和 Server，替换程序并从仓库根目录 `.dev` 重新启动；
不需要先执行 `stop`。`build` 和 `package` 仍是生产构建，产物输出到
`dist/vogo`。

Server 的管理后台入口为 `/admin/`，会员门户入口为 `/`。统一构建必须同时生成并嵌入
`resource/public/admin` 与 `resource/public/portal`；缺少任一入口时构建失败。
运行时缺少门户的 GET/HEAD 请求返回 404，不跳转到后台。两套前端都使用同源 `/api/v1`。
源码开发分别使用 `pnpm dev:antd-vogo` 和 `pnpm dev:portal`，访问各自 Vite 地址；
门户开发端口为 5178，`/api` 代理到本地 Server 8888 端口。

## 命令

```bash
# 只打印解析后的构建、启动或停止动作，不修改文件和进程
./scripts/vogo/vogo.sh --dry-run build

# 构建 Server、前端，以及内嵌固定配置/Server CA 的 Agent 基础模板
./scripts/vogo/vogo.sh build

# 构建后生成 dist/vogo/packages/vogo-<build-id>-<os>-<arch>.tar.gz
./scripts/vogo/vogo.sh package

# 本地调试：重新编译打包，自动停止旧服务，再启动 .dev 中的新程序
./scripts/vogo/vogo.sh

# run 是上述默认行为的显式别名
./scripts/vogo/vogo.sh run

# 查看状态或停止上述全部进程
./scripts/vogo/vogo.sh status
./scripts/vogo/vogo.sh stop
```

也可以使用根 `package.json` 中的快捷命令：`pnpm build:vogo`、
`pnpm package:vogo`、`pnpm run:vogo`、`pnpm status:vogo` 和
`pnpm stop:vogo`。

`build` 和 `package` 面向生产发布。`build` 会执行以下工作：

1. 分别构建 `@vben/web-antd-vogo`（base 为 `/admin/`）和 `@vben/portal`（base 为 `/`）。
2. 将产物放入本次临时目录的 `resource/public/admin` 和 `resource/public/portal`，验证两个首页及其引用资源均已内嵌，通过 GoFrame `gf pack` 生成临时
   `internal/packed` 资源代码，再编译为包含 Server 和前端的单一
   `dist/vogo/builds/<build-id>/server/vogo-server`。生成代码在编译完成或失败后都会清理，前端不再作为独立目录交付。
3. 发现 `apps/agent/*/go.mod`。目录根存在 `main.go` 时，使用 GoFrame `gf pack` 将
   `VOGO_AGENT_BASE_CONFIG` 指定的发布级固定配置和
   `VOGO_AGENT_SERVER_CA` 指定的公开 Server 根 CA 编入模板，再按
   `VOGO_AGENT_TARGETS` 交叉编译为 `agents/vogo-agent-<类型>-<os>-<arch>`。
   `bundle`、`client`、`common`、`shared` 和 `pkg` 等无 `main.go` 的模块不会成为可执行模板。
4. 写入 `VERSION` 和本运行说明，按白名单复制生产部署文件到 `deploy/`（compose、Caddyfile、配置与环境变量模板、
   备份恢复脚本和部署手册；不含 `Dockerfile` 和部署者本地的 `.env`、`config.yaml`、`data/`），并将
   `dist/vogo/current` 原子切换到最新构建的符号链接。
   每次构建使用新目录，因此不会把上一版本已经删除的静态资源或 Agent 混入新包。
   `package` 再将当前这次构建（`server/`、`agents/`、`VERSION`、`RUNNING.md`、`deploy/`）压缩为发布包；
   历史构建由部署侧按保留策略清理。

新 Agent 使用 `apps/agent/<agent-name>/go.mod` 和目录根 `main.go`，并提供同样的
GoFrame 资源入口，脚本即可发现；共享模块不会成为可执行模板。

无参数或 `run` 不依赖 `dist/vogo/current` 中的发布产物；它先在 `.dev/.build.*` 临时目录中
重新生成并检查当前平台的本地调试产物，成功后按 Agent → Server 的顺序停止旧进程，
再将新程序放入 `.dev/server`、`.dev/templates` 和 `.dev/agents`。启动顺序为 Server → 健康检查 → Agent。
编译失败会保留旧服务和旧可执行程序；旧进程停止失败时保留其 PID 文件并退出，禁止替换或启动新程序。
新服务启动失败时会清理本轮已启动的进程。重启复用已有 PKI、日志和 Agent 身份数据。
每个可运行 Agent 都会在模板末尾追加
`tenantId=default`、`environment=default` 且不包含一次性票据的 footer。生产发布应显式设置
`VOGO_AGENT_BASE_CONFIG`、`VOGO_AGENT_SERVER_CA` 和 `VOGO_AGENT_TARGETS` 后执行 `build` 或 `package`。

GoFrame 资源代码先生成到本次临时目录，再替换指定的 `zz_build_pack_data.go`，因此已有生成文件也不会触发覆盖确认。
默认每次都重新编译；显式设置 `VOGO_DEV_SKIP_BUILD=1` 时复用现有本地程序，仍会自动停止并重新启动托管服务。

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

- `server-fullchain.crt`、`server.key`：由平台管理员上传到“Agent中心 / Agent 配置 /
  Gateway 服务端证书”；也可分别配置到 Server 的 `agentManager.tls.certFile/keyFile`
  作为数据库尚未配置证书时的部署回退。
- `server-ca.crt`：通过 `VOGO_AGENT_SERVER_CA` 在发布构建时直接编入 Agent 模板；
  固定基础配置中的 `server.tls.serverName` 必须匹配生成证书时设置的 DNS SAN。
- `agent-client-ca.crt`、`agent-client-ca.key`：在“Agent中心 / Agent 配置 /
  证书 CA”中导入。CA 私钥写入后由 Server 加密保存，不会回显。
- `server-ca.key`：只用于重新签发网关证书，应离线或交由部署 Secret 管理，不提供给
  Server 运行进程或 Agent。

脚本不会生成 Agent 客户端叶子证书。Agent 首次接入时在本地生成私钥和 CSR，Server
按照租户、运行环境、机器和 Agent 身份自动签发节点证书。

## 构建、运行配置和密钥边界

生产构建前准备共享 Agent 资源；本地调试则直接构建到 `.dev`：

```bash
export VOGO_AGENT_BASE_CONFIG=/absolute/path/to/immutable-agent-config.yaml
export VOGO_AGENT_SERVER_CA=/absolute/path/to/server-ca.crt
export VOGO_AGENT_TARGETS='linux/amd64 linux/arm64 windows/amd64 windows/arm64'
./scripts/vogo/vogo.sh build

export VOGO_SERVER_CONFIG=/absolute/path/to/server-config

# 重建 Server+内嵌前端和当前平台全部 Agent，然后自动重启
./scripts/vogo/vogo.sh
```

本地调试未设置 `VOGO_SERVER_CONFIG` 时，默认读取 `apps/server/manifest/config`。生产环境必须显式指向外部运行配置目录。

- 固定基础配置只包含所有租户共享的 SaaS WSS 地址、Server Name、运行限制和本地相对路径；
  禁止包含 `tenantId`、运行环境、一次性票据、长期 Bearer Token 或 `caFile`。
- `VOGO_SERVER_CONFIG` 是包含 `config.yaml` 的 GoFrame 配置目录（`GF_GCFG_PATH` 只接受目录）。运行 Server
  时，需要在该运行时配置中启用 `agentManager.enabled`，并在后台「系统管理 → 系统配置 → 加密主密钥」配置好主密钥。
  管理 Server 可以在没有 Gateway 证书时先启动；平台管理员随后在 Agent中心 UI 上传服务端
  Fullchain 和私钥并核对根指纹，客户端 CA 则按运行环境保存。文件证书仅作为启动回退。
- 生产 Server 通过 `VOGO_AGENT_TEMPLATE_DIR` 读取 Agent 基础模板；未设置时默认指向
  `dist/vogo/current/agents`。管理员在 UI 选择 Agent 配置、OS、架构和接入方式后，Server 在模板末尾追加
  `tenantId + environment + 可选一次性票据` 并下载。基础模板自身不能启动。
- 无参数或 `run` 会先构建后台和门户，使用 GoFrame `gf pack` 将前端嵌入 `.dev/server/vogo-server`；
  再编译当前 `GOOS/GOARCH` 的全部可执行 Agent 模板，并在末尾追加
  `default/default` 且无一次性票据的 footer；临时构建全部成功并停止旧服务后，成品写入 `.dev/agents`。Server 读取
  `.dev/templates` 作为本地下载模板目录。
- 本地开发默认使用隔离的 `.dev/pki`；该目录不存在时脚本会生成一套仅用于 localhost 的证书。
  只有显式设置 `VOGO_DEV_PKI_DIR` 时才读取其他 PKI 目录，且网关证书必须包含 localhost SAN。
  生成客户端签发 CA 不等于完成 Server 配置；首次启动后仍需在
  “Agent中心 / Agent 配置 / 证书 CA”导入并绑定
  `agent-client-ca.crt` 和 `agent-client-ca.key` 到 `default` 运行环境。
- 本地 Agent footer 故意不包含一次性票据，因此首次接入节点状态为 `pending`；需在
  “Agent中心 / Agent管理”手工批准后才可用。客户端 CA 尚未配置或 Server 暂不可用时，
  Agent 保持运行并按 1、2、4、5 秒上限退避重试；配置完成后会自动继续接入。
- 下载后的 Agent 不读取外部配置。机器 ID、Agent ID、Bearer Token、客户端证书和私钥由
  Agent 首次运行时生成并写入其本地数据目录。
- `VOGO_DEV_DIR`、`VOGO_RUNTIME_DIR` 和 `VOGO_AGENT_RUN_DIR` 可覆盖本地构建、运行状态和 Agent 目录；
  `VOGO_RELEASE_DIR` 只覆盖生产 `build/package` 输出根目录。

无参数或 `run` 为了完成本地一键调试，会在 `.dev/pki` 尚无完整证书时调用
`generate-agent-pki.sh`；它不会生成 Agent Token 或一次性票据。生产 `build/package`
不隐式生成 PKI，发布包会包含公开 Server 根 CA
和无租户身份的 Agent 模板，但不会包含 Server 配置、CA 私钥、租户 ID、一次性票据、
Bearer Token 或客户端私钥。下载时选择“内置票据”的成品二进制属于敏感的短期交付物；
选择“人工审批”的成品二进制不含票据。默认 Server 配置目录或显式指定的
`VOGO_SERVER_CONFIG` 不存在时，开发启动会直接失败。

在本地 `.dev` 和 `build/package` 产生的二进制中，前端静态文件和 `/api/v1` 都由同一个 Server 进程提供；
启动后不会再运行独立 Vite 进程。本地编译产物由脚本显式设置 `GF_GMODE=develop`，生产发布不会继承该设置；
构建阶段仍需要 Node、pnpm 和 GoFrame CLI。
该脚本不是生产进程守护器。生产部署使用 Docker Compose 方案：镜像由 `deploy/Dockerfile` 在仓库根目录构建，
Caddy 提供 TLS 和反向代理，步骤、密钥清单和整库备份见 [deploy/README.md](../../deploy/README.md)
（发布包里是 `deploy/README.md`）。

## 进程和日志

统一启动器在 `.dev` 中保留本地产物、工具、PKI、日志和 PID：

```text
.dev/
├── server/              # Server 的运行目录
│   ├── vogo-server
│   └── vogo/            # Server 的数据目录：日志文件、附件、租户备份、本地主密钥等
├── templates/
│   └── vogo-agent-<类型>-<os>-<arch>
├── agents/
│   └── vogo-agent-<类型>
├── tools/
│   └── vogo-agent-pack
├── pki/                 # 默认的 localhost 开发 PKI
│   └── ...
└── runtime/
    ├── logs/
    │   ├── server.log
    │   └── agent-vogo-agent-<类型>.log
    └── pids/
        ├── server.pid
        └── agent-vogo-agent-<类型>.pid
```

`status` 和 `stop` 只读取 `.dev/runtime` 中的受管记录（或 `VOGO_RUNTIME_DIR` 指定的目录）。
`stop` 会先停止全部 Agent，再停止 Server。每个进程发送信号前都会核对 PID 对应命令仍是记录的可执行文件，
然后发送 `SIGTERM` 并最多等待 30 秒；陈旧或被复用的 PID 只删除记录，不发送信号。超时后脚本
保留进程和 PID 文件并返回失败，不会使用 `SIGKILL`。`run` 使用私有 umask 创建 PID 和日志，运行时目录
仍必须保持在版本库外。

## 脚本契约测试

```bash
bash scripts/tests/vogo_test.sh
bash scripts/tests/generate_agent_pki_test.sh
bash scripts/tests/deploy_backup_test.sh
```

第一项测试通过 `--dry-run` 和隔离的假进程验证组件发现、构建、打包、启动、状态和停止契约，
并调用 `vogo_restart_test.sh`，使用临时项目与构建桩验证连续无参数重启、无交互资源覆盖、
构建失败保留旧服务、停止失败拒绝启动及 Agent 身份数据保留；不会真正构建项目产物。
第二项会在临时目录生成短期测试证书，验证证书链、SAN、用途、权限、
防覆盖和参数边界，退出时删除全部测试密钥。
第三项在临时目录验证整库备份的保留规则（用假日期的空备份）、参数校验、`init-env.sh` 和 `docker compose config`
（不拉取镜像、不启动容器）。设置 `VOGO_BACKUP_IT_CONTAINER=<本机 PostgreSQL 容器名>` 时，另在该容器里创建一次性库
`vogo_deleted_test_bak`，真实备份后恢复到 `vogo_deleted_test_bak_restore`，逐表核对行数、属主、权限和 RLS 策略，
结束时删除这两个库；两个库已存在时拒绝运行。

CI 在两个前端生产构建后运行 `scripts/ci/test-embedded-frontends.sh`，使用真实 GoFrame 资源打包、校验两个首页及其 JS/CSS 引用，并编译 Server。该检查不启动 Server、不需要业务数据库或 Agent 密钥；临时资源代码与二进制在退出时清理。

2026-09-27 验证：两套生产 dist 经真实 `gf pack` 后，内嵌首页及本地资源引用检查通过，Server 编译通过；全量 Go 测试、磁盘/内嵌门户 GET/HEAD 与缺失返回 404、隔离构建和重启夹具均通过。没有启动实际业务服务或完整 Agent 发布；Agent 发布配置仍需由部署环境提供。没有额外主动逻辑。
