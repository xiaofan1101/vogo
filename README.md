# Vogo

**English** | [中文](README.zh-CN.md) | [日本語](README.ja-JP.md)

Vogo is a multi-tenant application with a GoFrame Server, a Vue/Vben administration UI, a separate member portal, and independently deployed Agents. The backend owns authentication, tenant isolation, permissions, business operations, and background workers.

## Product and repository map

| Path | Purpose | Runtime / output |
| --- | --- | --- |
| [server](server/) | GoFrame HTTP API, tenant services, workers, Agent gateway | Server binary; API prefix `/api/v1` |
| [web/apps/web-antd-vogo](web/apps/web-antd-vogo/) | Product administration UI | Embedded in Server at `/admin/` |
| [web/apps/portal](web/apps/portal/) | Member website; member accounts and sessions are separate from administrators | Embedded in Server at `/` |
| [agent](agent/README.md) | `task` executor, shared `client` transport and `bundle` codec | Separate Agent executable; outbound WSS connection to Server |
| [web](web/README.md) | Vben frontend workspace; upstream files stay as they are. See [upstream merges](docs/vogo/development/upstream-merge.md) | Install, develop and build the frontends from this directory |
| [web/packages](web/packages/) | Shared frontend components and libraries | Dependencies of the frontend applications |
| [web/internal](web/internal/) | Frontend build and development tooling | Workspace tools; distinct from Go's `server/internal/` |
| [docker](docker/) | Middleware environment definitions | PostgreSQL and Redis are the core local dependencies |
| [scripts](scripts/vogo/README.md) | Product build, package and local process management | `dist/vogo` releases; `.dev` local runtime |

The `web-antd`, `web-antdv-next`, `web-ele`, `web-naive`, `web-tdesign` (in `web/apps`), and `web/playground` apps remain Vben reference applications. `web/docs` contains the upstream UI documentation site. They are separate from Vogo's product release; product releases build only `web-antd-vogo` and `portal`. Shared-library and workspace checks can also cover these reference apps.

## Local development

Requirements: Node **24.16.0** from [.node-version](web/.node-version), pnpm **11.16.0** from [package.json](web/package.json), Go **1.26** from [server/go.mod](server/go.mod), GoFrame CLI **v2.10.0**, PostgreSQL and Redis. See [middleware definitions](docker/) for local containers and ports; review their local settings before starting them.

Install the frontend dependencies in `web/`:

```sh
(cd web && pnpm install --frozen-lockfile)
go install github.com/gogf/gf/cmd/gf/v2@v2.10.4
```

Prepare an **empty PostgreSQL database** as the operator. The table-creating account (for example the one used by Archery) executes [public.sql](server/manifest/sql/public.sql), [tenant_partitions.sql](server/manifest/sql/tenant_partitions.sql) and then [shared.sql](server/manifest/sql/shared.sql); they only create tables, indexes, row-level security, the tenant partition functions and seed data, and reference no database account. Tenant tables are partitioned per tenant and the partition functions run as the table-creating account, so that account keeps its CREATE privilege on the database. A DBA then executes [roles.sql](server/manifest/sql/roles.sql) once to grant the runtime account (production needs only this one account). Development and test databases also run [devtool.sql](server/manifest/sql/devtool.sql) for the development-only visual table builder. These are current initialization snapshots, not repeatable upgrade scripts. Do not run them again on an initialized database. Runtime database access uses the restricted application role; initialization privileges do not belong to the Server process. See [database development standards](docs/vogo/development/database.md).

Set startup dependencies in [Server configuration](server/manifest/config/config.yaml), including the PostgreSQL and Redis connections and required security settings. Use environment-appropriate credentials; business configuration is maintained through the application's administrative features.

Run each command in a separate terminal:

```sh
# API server (default port 8888)
(cd server && gf run main.go)

# Administration UI (default Vite port 5666)
(cd web && pnpm dev:antd-vogo)

# Member portal (default Vite port 5178)
(cd web && pnpm dev:portal)
```

Open the Vite URLs printed in the terminals. Both frontend development servers proxy `/api` to `127.0.0.1:8888`; adjust their Vite configuration if the backend runs elsewhere. For frontend-only builds, run `pnpm build:antd-vogo` and `pnpm build:portal` in `web/`.

## Build and deployment

The production topology is one Server serving both frontends and the API, connected to PostgreSQL and Redis, plus separate Agents where task execution is needed. Administrator and member authentication remain independent. Server does not start Agent processes.

Run the `pnpm` commands below in `web/`, or run `./scripts/vogo/vogo.sh <command>` from the repository root.

| Command | Result |
| --- | --- |
| `make build` (in `server`) | Builds `dist/vogo/server/vogo-server` with both frontends embedded. Mount [config.yaml](server/manifest/config/README.md) beside the executable at runtime. |
| `pnpm build:vogo` | Builds Server with both frontends and Agent templates in `dist/vogo` |
| `pnpm package:vogo` | Creates the release archive without Server deployment credentials |
| `pnpm run:vogo` | Builds and starts Server plus local Agent processes under `.dev` |
| `pnpm status:vogo` / `pnpm stop:vogo` | Inspects or stops only processes managed by the local launcher |

Production builds require the Agent base configuration and public Server CA. Agent templates receive tenant/environment enrollment information when downloaded from Agent Center. The local launcher handles development PKI and process ownership; production uses an external process supervisor; the Server reads only the configuration embedded at build time, and other runtime settings live in System settings. Follow [unified build and deployment](scripts/vogo/README.md) and [Agent identity and deployment](agent/README.md) for the complete resource, certificate and startup contract.

Generic `pnpm dev` and `pnpm build` operate on the wider Vben workspace. Use the product commands above for Vogo development and releases.

## Validation and development rules

```sh
cd web
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
(cd ../server && VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN= VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test ./...)
```

The Go command above skips database integration tests. [Full verification](docs/vogo/development/full-verification.md) documents the full suite, dedicated disposable PostgreSQL database, role/isolation assertions, embedded frontend validation, and Agent/script checks. Skipped database tests do not establish database correctness.

This project is developed as a new system: maintain one current contract, update callers directly, and remove obsolete implementations instead of keeping compatibility branches. Follow [AGENTS.md](AGENTS.md) and the [backend](docs/vogo/development/backend.md), [frontend](docs/vogo/development/frontend.md), and [database](docs/vogo/development/database.md) development standards. The [architecture review and remediation tracker](docs/vogo/history/2026-09-27-architecture-review.md) distinguishes original findings from completed changes and remaining work.

## Upstream and license

The frontend framework and reference applications are based on [Vue Vben Admin](https://github.com/vbenjs/vue-vben-admin). Its [documentation](https://doc.vben.pro/) describes the upstream UI framework. Vogo's product commands and deployment contract are documented in this repository. Original attribution is retained in [LICENSE](LICENSE).
