# Vogo

**中文** | [English](README.md) | [日本語](README.ja-JP.md)

Vogo 是一个多租户业务系统，由 GoFrame Server、Vue/Vben 管理后台、独立会员门户和独立部署的 Agent 组成。后端负责认证、租户隔离、权限、业务操作和后台任务。

## 产品与目录

| 目录 | 用途 | 运行方式与产物 |
| --- | --- | --- |
| [server](server/) | GoFrame HTTP API、租户业务、Worker 和 Agent 网关 | Server 二进制；API 前缀 `/api/v1` |
| [web/apps/web-antd-vogo](web/apps/web-antd-vogo/) | Vogo 主后台 | 构建后内嵌 Server，入口 `/admin/` |
| [web/apps/portal](web/apps/portal/) | 会员网站；会员账号与会话独立于管理员 | 构建后内嵌 Server，入口 `/` |
| [agent](agent/README.md) | `task` 执行器、共享 `client` 通信和 `bundle` 编解码模块 | 独立 Agent 程序，通过 WSS 主动连接 Server |
| [web](web/README.zh-CN.md) | Vben 前端工作区，上游文件保持原样；合并上游见 [web 目录与上游合并](docs/vogo/development/upstream-merge.md) | 前端的安装、开发和构建命令都在这个目录运行 |
| [web/packages](web/packages/) | 前端共享组件和库 | 由前端应用引用 |
| [web/internal](web/internal/) | 前端构建、检查和开发工具 | 工作区工具，与 Go 的 `server/internal/` 职责不同 |
| [docker](docker/) | 中间件环境定义 | 本地核心依赖为 PostgreSQL、Redis |
| [scripts](scripts/vogo/README.md) | 产品构建、打包和本地进程管理 | 发布产物在 `dist/vogo`，本地运行目录为 `.dev` |

`web-antd`、`web-antdv-next`、`web-ele`、`web-naive`、`web-tdesign`（在 `web/apps`）和 `web/playground` 保留为 Vben 参考应用；`web/docs` 为上游 UI 文档站。它们与 Vogo 产品发布范围分开：产品发布只构建主后台和会员门户，共享包及工作区检查仍可能覆盖参考应用。

## 本地开发

准备 [.node-version](web/.node-version) 指定的 Node **24.16.0**、[package.json](web/package.json) 指定的 pnpm **11.16.0**、[Server go.mod](server/go.mod) 指定的 Go **1.26**、GoFrame CLI **v2.10.0**，以及 PostgreSQL、Redis。本地容器和端口定义见 [docker](docker/)，启动前核对其中的开发配置。

在 `web/` 安装前端依赖：

```sh
(cd web && pnpm install --frozen-lockfile)
go install github.com/gogf/gf/cmd/gf/v2@v2.10.4
```

由操作者准备**空 PostgreSQL 数据库**，先由建表账号（例如 Archery 用的账号）依次执行 [public.sql](server/manifest/sql/public.sql)、[tenant_partitions.sql](server/manifest/sql/tenant_partitions.sql) 和 [shared.sql](server/manifest/sql/shared.sql)，它们只建表、索引、行级安全、租户分区函数和写种子数据，不涉及任何数据库账号；租户业务表按租户分区，分区函数以建表账号的身份建分区，所以这个账号要一直保留本库的建对象权限；再由运维执行一次 [roles.sql](server/manifest/sql/roles.sql) 给运行账号授权，线上只需要这一个账号。开发库和测试库还要执行 [devtool.sql](server/manifest/sql/devtool.sql)，准备只在开发环境可用的可视化建表。它们是当前初始化快照，不是可以反复运行的升级脚本，不能在已初始化的库上重复执行。Server 运行使用受限应用角色，不使用初始化管理员权限；细则见 [数据库开发规范](docs/vogo/development/database.md)。

在 [Server 启动配置](server/manifest/config/config.yaml) 中配置 PostgreSQL、Redis 连接和必需的安全设置，凭据按运行环境提供；业务配置通过系统后台管理。

分别打开终端运行：

```sh
# API 服务，默认端口 8888
(cd server && gf run main.go)

# 管理后台，Vite 默认端口 5666
(cd web && pnpm dev:antd-vogo)

# 会员门户，Vite 默认端口 5178
(cd web && pnpm dev:portal)
```

访问各终端打印的 Vite 地址。两套前端开发服务均将 `/api` 代理到 `127.0.0.1:8888`；后端地址变化时调整对应 Vite 配置。仅构建前端时在 `web/` 运行 `pnpm build:antd-vogo` 和 `pnpm build:portal`。

## 构建与部署

生产拓扑为一个 Server 提供后台、门户和 API，连接 PostgreSQL、Redis；需要任务执行时独立部署 Agent。管理员与会员认证保持独立，Server 本身不启动 Agent 进程。

下表的 `pnpm` 命令在 `web/` 运行；也可以在仓库根目录直接运行 `./scripts/vogo/vogo.sh <子命令>`。

| 命令 | 用途 |
| --- | --- |
| `pnpm build:vogo` | 构建两套前端并内嵌 Server，同时构建 Agent 模板，输出到 `dist/vogo` |
| `pnpm package:vogo` | 构建并生成发布压缩包 |
| `pnpm run:vogo` | 重新编译并在 `.dev` 下启动 Server 和本地 Agent 进程 |
| `pnpm status:vogo` / `pnpm stop:vogo` | 查看或停止本地启动器管理的进程 |

生产构建需要提供 Agent 固定基础配置和公开 Server 根 CA。管理员从 Agent中心下载时，Server 为模板附加租户、环境和接入信息。本地启动器管理开发 PKI 与进程，生产部署由外部进程管理器及运行配置接管。完整的资源、证书和启动契约见 [统一构建与调试](scripts/vogo/README.md)、[Agent 身份与部署](agent/README.md)。

通用 `pnpm dev`、`pnpm build` 面向整个 Vben 工作区；Vogo 开发和发布使用上表的产品命令。

## 验证与开发规则

```sh
cd web
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
(cd ../server && VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN= VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test ./...)
```

上述 Go 命令跳过数据库集成测试。[完整验证](docs/vogo/development/full-verification.md) 说明完整验证范围、专用可销毁 PostgreSQL 测试库、角色与隔离断言、前端内嵌验证，以及 Agent 和脚本检查。数据库测试跳过不代表通过。

项目按全新系统开发，只维护当前的一套契约，直接更新调用方并删除废弃实现，不保留历史兼容分支。开发遵循 [AGENTS.md](AGENTS.md) 和 [后端](docs/vogo/development/backend.md)、[前端](docs/vogo/development/frontend.md)、[数据库](docs/vogo/development/database.md) 开发规范。[架构审查及整改进度](docs/vogo/history/2026-09-27-architecture-review.md) 区分基线问题、已完成修改和待处理事项。

## 上游与许可证

前端框架和参考应用基于 [Vue Vben Admin](https://github.com/vbenjs/vue-vben-admin)，其 [文档](https://doc.vben.pro/) 用于查阅上游 UI 框架。Vogo 的产品命令和部署方式以本仓库说明为准；原作者归属保留在 [LICENSE](LICENSE) 中。
