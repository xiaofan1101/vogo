# Vogo 统一构建与调试

`scripts/vogo` 只放 Vogo 自带的脚本。基于本项目做二次开发时，自己的脚本放在 `scripts/` 下，不用改这个目录。

`scripts/vogo/vogo.sh` 是 Server、后台 `web-antd-vogo`、会员门户 `portal` 和 Agent 的统一构建、启动与停止入口。脚本只管理自己在
`.dev/runtime/pids` 记录的进程，不扫描或终止其他 Vogo/Go/Node 进程。无参数或 `run`
会重新编译后台和门户，通过 GoFrame 将静态资源嵌入编译后的 Server，同时编译当前平台的全部可执行 Agent。
全部编译成功后，自动停止正在运行的托管 Agent 和 Server，替换程序并从仓库根目录 `.dev` 重新启动；
不需要先执行 `stop`。`server`、`build` 和 `package` 输出到 `dist/vogo`。线上发布用 `server` 下的
`make build`，它调用 `server`。Server 只内嵌前端，部署时在可执行文件同目录只读挂载 `config.yaml`，
见[生产部署说明](../../server/manifest/config/README.md)。

Server 的管理后台入口为 `/admin/`，会员门户入口为 `/`。统一构建必须同时生成并嵌入
`resource/public/admin` 与 `resource/public/portal`；缺少任一入口时构建失败。
运行时缺少门户的 GET/HEAD 请求返回 404，不跳转到后台。两套前端都使用同源 `/api/v1`。
源码开发时在 `web/` 分别运行 `pnpm dev:antd-vogo` 和 `pnpm dev:portal`，访问各自 Vite 地址；
门户开发端口为 5178，`/api` 代理到本地 Server 8888 端口。

## 命令

```bash
# 只打印解析后的构建、启动或停止动作，不修改文件和进程
./scripts/vogo/vogo.sh --dry-run build

# 只构建 Server（内嵌两个前端）：dist/vogo/server/vogo-server，
# 与 server 下的 make build 相同
./scripts/vogo/vogo.sh server

# 构建 Server、前端，以及内嵌固定配置/Server CA 的 Agent 基础模板；
./scripts/vogo/vogo.sh build

# 构建后生成 dist/vogo/packages/vogo-<版本>-<时间>-<进程号>-<os>-<arch>.tar.gz
./scripts/vogo/vogo.sh package

# 本地调试：重新编译打包，自动停止旧服务，再启动 .dev 中的新程序
./scripts/vogo/vogo.sh

# run 是上述默认行为的显式别名
./scripts/vogo/vogo.sh run

# 查看状态或停止上述全部进程
./scripts/vogo/vogo.sh status
./scripts/vogo/vogo.sh stop
```

合并上游 Vben 用 `./scripts/vogo/merge-upstream.sh`，见[说明](../../docs/vogo/development/upstream-merge.md)。

也可以在 `web/` 使用 `package.json` 中的快捷命令：`pnpm build:vogo`、
`pnpm package:vogo`、`pnpm run:vogo`、`pnpm status:vogo` 和
`pnpm stop:vogo`。

`server`、`build`、`package` 不接受环境名或 Server 配置文件。发布的 Server 默认编译成 linux/amd64，
可用 `VOGO_SERVER_TARGET`（例如 `linux/arm64`）改。`server` 只做下面第 1、2 步，产物在
`dist/vogo/server/vogo-server`，旁边写 `VERSION`。`build` 会执行以下全部工作。

1. 分别构建 `@vben/web-antd-vogo`（base 为 `/admin/`）和 `@vben/portal`（base 为 `/`）。
2. 在临时目录内只放 `resource/public/admin` 和 `resource/public/portal`，用 GoFrame `gf pack` 生成临时资源代码，
   验证两个首页、引用资源和配置目录隔离，再用 `gf build` 加 `vogo_release` 标签编译
   `dist/vogo/builds/<build-id>/server/vogo-server`。gf build 写入版本（`-v`，即 `VOGO_VERSION` 或 git describe）、
   提交和 UTC 构建时间，`vogo-server version`、启动日志和后台服务监控显示这三项。`hack/config.yaml` 不设 `packSrc`，
   gf build 不会再把整个 `manifest`（含本地开发配置）打进去。生成代码在编译完成或失败后都会清理，前端不再作为独立目录交付。
3. 发现 `agent/*/go.mod`。目录根存在 `main.go` 时，使用 GoFrame `gf pack` 将
   `VOGO_AGENT_BASE_CONFIG` 指定的发布级固定配置和
   `VOGO_AGENT_SERVER_CA` 指定的公开 Server 根 CA 编入模板，再按
   `VOGO_AGENT_TARGETS` 交叉编译为 `agents/vogo-agent-<类型>-<os>-<arch>`。
   `bundle`、`client`、`common`、`shared` 和 `pkg` 等无 `main.go` 的模块不会成为可执行模板。
4. 写入 `VERSION` 和本运行说明，并将 `dist/vogo/current` 原子切换到最新构建的符号链接。
   每次构建使用新目录，因此不会把上一版本已经删除的静态资源或 Agent 混入新包。
   `package` 再将当前这次构建（`server/`、`agents/`、`VERSION`、`RUNNING.md`）压缩为发布包；
   历史构建由部署侧按保留策略清理。

新 Agent 使用 `agent/<agent-name>/go.mod` 和目录根 `main.go`，公共代码引用 `agent/client`（见 [Agent 说明](../../agent/README.md#shared-code-and-new-agent-types)），并提供同样的
GoFrame 资源入口、`cmd/prepare-template` 输入检查和 `TestEmbeddedAgentTemplate` 资源校验，脚本即可发现；共享模块不会成为可执行模板。

无参数或 `run` 不依赖 `dist/vogo/current` 中的发布产物；它先在 `.dev/.build.*` 临时目录中
重新生成并检查当前平台的本地调试产物，成功后按 Agent → Server 的顺序停止旧进程，
再将新程序放入 `.dev/server`、`.dev/templates` 和 `.dev/agents`。启动顺序为 Server → 健康检查 → Agent。
编译失败会保留旧服务和旧可执行程序；旧进程停止失败时保留其 PID 文件并退出，禁止替换或启动新程序。
新服务启动失败时会清理本轮已启动的进程。重启复用已有 PKI、日志和 Agent 身份数据。
每个可运行 Agent 都会在模板末尾追加
`tenantId=default`、`environment=default` 且不包含一次性票据的 footer。生产发布应显式设置
`VOGO_AGENT_BASE_CONFIG`、`VOGO_AGENT_SERVER_CA` 和 `VOGO_AGENT_TARGETS` 后执行 `build` 或 `package`。

发布构建在独立临时目录生成 GoFrame 资源代码。Server 源码目录已有 `zz_build_pack_data.go` 时中止。Agent 通过 Go 的 `-overlay` 让资源校验和所有目标平台的编译使用本次临时文件，保留其他构建在源码目录中的同名文件。
默认每次都重新编译；显式设置 `VOGO_DEV_SKIP_BUILD=1` 时复用现有本地程序，仍会自动停止并重新启动托管服务。

## 生成 Agent mTLS PKI

首次部署可以使用独立脚本生成网关和 Agent 接入所需的两套信任根：

```bash
./scripts/vogo/generate-agent-pki.sh \
  --server-name scheduler.example.com \
  --dns agent-gateway.example.com \
  --ip 10.0.0.10
```

默认输出到版本库外的 `.vogo/pki`。已有文件不会被覆盖；确认需要整体重签时才使用
`--force`。可通过 `--out-dir` 指定私有目录，通过 `--ca-days` 和
`--server-days` 设置 1–3650 天的有效期。脚本生成：

- `server-fullchain.crt`、`server.key`：由平台管理员上传到“Agent中心 / Agent 配置 / Gateway 服务端证书”；也可分别配置到 Server 的 `agentManager.tls.certFile/keyFile`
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

本地调试未设置 `VOGO_SERVER_CONFIG` 时，默认读取 `server/manifest/config`。生产部署须在可执行文件同目录
只读挂载一份 `config.yaml`，权限建议为 `0400` 或 `0440`。文件必须包含实际的数据库、Redis 和两个独立的 JWT 签名密钥。
数据库和 Redis 默认使用 TLS，可分别显式配置 `database.default.extra: sslmode=disable`、`redis.default.tls: false`。
真实凭据禁止进入 Git、镜像层、构建参数和日志。修改挂载配置后重启所有节点。

- 固定基础配置只包含所有租户共享的 SaaS WSS 地址、Server Name、运行限制、启用的任务类型和内置脚本设置；
  禁止包含 `tenantId`、运行环境、一次性票据、长期 Bearer Token、`caFile` 或任何数据目录下的路径。
- 发布前，构建脚本通过 [prepare-template](../../agent/task/cmd/prepare-template/main.go) 严格读取单份 [示例格式](../../agent/task/manifest/config/config.example.yaml) 的 YAML，重新编码后只打包公共字段。机器和 Agent ID 由安装端生成。网关地址不带用户信息、查询参数或片段。标签和值会公开给所有下载者，务必确认其中没有凭据或租户资料。根证书必须是一份在有效期内、自签名的 PEM 格式 Server 根 CA，不能附加其他证书、私钥或说明。检查失败不会创建发布目录。
- Agent 数据目录固定：发布模板（`build/package`）用 `-ldflags "-X vogo-agent-client/config.buildMode=release"`
  标记，数据在 `/data/vogo/agent`（Windows `C:\ProgramData\vogo\agent`，只允许 SYSTEM、管理员和运行 Agent 的账号访问，权限过宽时拒绝启动）；本地运行不加标记，数据在 Agent 运行目录下的
  `vogo/agent`，即 `.dev/agents/vogo/agent`。
- `VOGO_SERVER_CONFIG` 是包含 `config.yaml` 的本地配置目录。本地启动时脚本把它复制到 `.dev/runtime/server-config/config.yaml`，
  只改 `agentManager.enabled/address/tls.certFile/tls.keyFile/packaging.templateDir` 指向本地网关和 `.dev` 的证书、模板，
  再用命令行参数 `--gf.gcfg.path` 让 Server 读这份配置；运行模式照原配置的 `system.mode`（本地是 develop）。
  线上 Server 在该环境的配置文件里启用 `agentManager.enabled`，并在后台「Server中心 → 加密主密钥」配置好主密钥。
  管理 Server 可以在没有 Gateway 证书时先启动；平台管理员随后在 Agent中心 UI 上传服务端
  Fullchain 和私钥并核对根指纹，客户端 CA 则按运行环境保存。文件证书仅作为启动回退。
- 线上 Server 从该环境配置文件的 `agentManager.packaging.templateDir` 读取 Agent 基础模板（默认 `./agents`）。管理员在 UI 选择 Agent 配置、OS、架构和接入方式后，Server 在模板末尾追加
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
  Agent 首次运行时生成并写入其数据目录。
- 本地 Agent 启用 `http`、`python`、`go` 三种任务类型；Python 内置脚本用本机 `/usr/bin/python3` 运行（macOS 自带）。
  批准节点后，任务中心编辑 Python、Go 任务时就能选到它报上来的内置脚本（例如 `example_echo`）。
- `VOGO_DEV_DIR`、`VOGO_RUNTIME_DIR` 和 `VOGO_AGENT_RUN_DIR` 可覆盖本地构建、运行状态和 Agent 目录；
  `VOGO_AGENT_TEMPLATE_DIR` 覆盖写进本地 Server 配置的模板目录（默认 `.dev/templates`）；
  `VOGO_RELEASE_DIR` 只覆盖生产构建输出根目录。
  这些都是构建机和本机上脚本自己的选项，Server 程序不读任何环境变量。

无参数或 `run` 为了完成本地一键调试，会在 `.dev/pki` 尚无完整证书时调用
`generate-agent-pki.sh`；它不会生成 Agent Token 或一次性票据。生产 `build/package`
不隐式生成 PKI，发布包包含公开 Server 根 CA
和无租户身份的 Agent 模板。禁止放入 Server 配置、CA 私钥、租户 ID、一次性票据、
Bearer Token 或客户端私钥。下载时选择“内置票据”的成品二进制属于敏感的短期交付物；
选择“人工审批”的成品二进制不含票据。默认 Server 配置目录或显式指定的
`VOGO_SERVER_CONFIG` 不存在时，开发启动会直接失败。

在本地 `.dev` 和 `build/package` 产生的二进制中，前端静态文件和 `/api/v1` 都由同一个 Server 进程提供；
启动后不会再运行独立 Vite 进程。运行模式由配置的 `system.mode` 决定：本地配置是 develop，
各线上环境的配置写 product；构建阶段仍需要 Node、pnpm 和 GoFrame CLI。
该脚本不是生产进程守护器，仓库里不维护生产部署方案。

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
bash scripts/vogo/tests/vogo_test.sh
bash scripts/vogo/tests/generate_agent_pki_test.sh
```

第一项测试通过 `--dry-run` 和隔离的假进程验证组件发现、构建、打包、启动、状态和停止契约，
并调用 `vogo_restart_test.sh`，使用临时项目与构建桩验证连续无参数重启、无交互资源覆盖、
构建失败保留旧服务、停止失败拒绝启动及 Agent 身份数据保留；不会真正构建项目产物。
第二项会在临时目录生成短期测试证书，验证证书链、SAN、用途、权限、
防覆盖和参数边界，退出时删除全部测试密钥。

两个前端生产构建后运行 `scripts/vogo/ci/test-embedded-frontends.sh`，在隔离副本调用正式打包流程，检查错误输入被拒绝、两个前端首页及其 JS/CSS 引用、Agent 公开资源、实际解包内容和构建日志。验证版本查询、拒绝缺失和错误配置及错误脱敏时，进程在连接数据库前退出。临时资源代码与二进制在退出时清理。

2026-09-27 验证：两套生产 dist 经真实 `gf pack` 后，内嵌首页及本地资源引用检查通过，Server 编译通过；全量 Go 测试、磁盘/内嵌门户 GET/HEAD 与缺失返回 404、隔离构建和重启夹具均通过。没有启动实际业务服务或完整 Agent 发布；Agent 发布配置仍需由部署环境提供。没有额外主动逻辑。

## SQL 大数据量性能测试

`scripts/vogo/perf/sqlperf.sh` 在本机单独起一个 PostgreSQL 容器 `vogo-postgres-perf`（只监听 `127.0.0.1:15433`，免密码，参数接近 RDS 默认参数组），
不碰开发用的 `vogo-postgres` 和开发库。`all [N]` 依次采集完整连库测试发出的 SQL、按档位基数 N（默认 1000 万）造数据、跑三层测试、出报告，
结果写到 `server/temp/sqlperf/report.md`；采集时同时记录覆盖率（`test-postgres.sh` 设了 `VOGO_TEST_COVER_DIR` 就给每一步加
`-coverpkg=vogo/internal/... -coverprofile`），报告列出连库测试没执行过的数据库调用点（[完整验证](../../docs/vogo/development/full-verification.md)用 `callsites -strict` 对照 `callsites-allow.yaml` 检查，有就失败），并带上接口巡检（逐个调用全部接口）的汇总；
1000 万档的大库装好后保留复用（同档位、同一版初始化 SQL 时 `prepare` 直接复用；版本对不上时 `prepare`、`check`、`bench`、`scenario` 都停下，补好结构并核对后用 `tool prepare -n N -remark` 记版本，否则 `-force` 重装；改动数据的场景测试在副本上跑），
`destroy` 会连它一起删掉容器和数据卷。设计、档位、合格线见
[SQL 大数据量性能测试](../../docs/vogo/design/2026-12-14-sql-performance-test.md)。

```bash
./scripts/vogo/perf/sqlperf.sh all 10000000
```
