# Vogo

**English** | [中文](README.zh-CN.md) | [日本語](README.ja-JP.md)

Vogo is a multi-tenant application with a GoFrame Server, a Vue/Vben administration UI, a separate member portal, and independently deployed Agents. The backend owns authentication, tenant isolation, permissions, business operations, and background workers.

## Product and repository map

| Path                                      | Purpose                                                                       | Runtime / output                                             |
| ----------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------ |
| [apps/server](apps/server/)               | GoFrame HTTP API, tenant services, workers, Agent gateway                     | Server binary; API prefix `/api/v1`                          |
| [apps/web-antd-vogo](apps/web-antd-vogo/) | Product administration UI                                                     | Embedded in Server at `/admin/`                              |
| [apps/portal](apps/portal/)               | Member website; member accounts and sessions are separate from administrators | Embedded in Server at `/`                                    |
| [apps/agent](apps/agent/README.md)        | `task` executor, shared `client` transport and `bundle` codec                 | Separate Agent executable; outbound WSS connection to Server |
| [packages](packages/)                     | Shared frontend components and libraries                                      | Dependencies of the frontend applications                    |
| [internal](internal/)                     | Frontend build and development tooling                                        | Workspace tools; distinct from Go's `apps/server/internal/`  |
| [apps/docker](apps/docker/)               | Middleware environment definitions                                            | PostgreSQL and Redis are the core local dependencies         |
| [scripts/vogo](scripts/vogo/README.md)    | Product build, package and local process management                           | `dist/vogo` releases; `.dev` local runtime                   |

The `web-antd`, `web-antdv-next`, `web-ele`, `web-naive`, `web-tdesign`, and `playground` apps remain Vben reference applications. `docs/src` contains the upstream UI documentation site. They are separate from Vogo's product release; product CI builds `web-antd-vogo` and `portal`. Shared-library and workspace checks can also cover these reference apps.

## Local development

Requirements: Node **24.16.0** from [.node-version](.node-version), pnpm **11.16.0** from [package.json](package.json), Go **1.26** from [apps/server/go.mod](apps/server/go.mod), GoFrame CLI **v2.10.0**, PostgreSQL and Redis. See [middleware definitions](apps/docker/) for local containers and ports; review their local settings before starting them.

From this repository's root:

```sh
pnpm install --frozen-lockfile
go install github.com/gogf/gf/cmd/gf/v2@v2.10.4
```

Prepare an **empty PostgreSQL database** as the operator. With an initialization account allowed to create roles, execute [public.sql](apps/server/manifest/sql/public.sql) and then [shared.sql](apps/server/manifest/sql/shared.sql). These are current initialization snapshots, not repeatable upgrade scripts. Do not run them again on an initialized database. Runtime database access uses the restricted application role; initialization privileges do not belong to the Server process. See [database development standards](docs/vogo/standards/database-development.md).

Set startup dependencies in [Server configuration](apps/server/manifest/config/config.yaml), including the PostgreSQL and Redis connections and required security settings. Use environment-appropriate credentials; business configuration is maintained through the application's administrative features.

Run each command in a separate terminal:

```sh
# API server (default port 8888)
(cd apps/server && gf run main.go)

# Administration UI (default Vite port 5666)
pnpm dev:antd-vogo

# Member portal (default Vite port 5178)
pnpm dev:portal
```

Open the Vite URLs printed in the terminals. Both frontend development servers proxy `/api` to `127.0.0.1:8888`; adjust their Vite configuration if the backend runs elsewhere. Frontend-only builds are `pnpm build:antd-vogo` and `pnpm build:portal`.

## Build and deployment

The production topology is one Server serving both frontends and the API, connected to PostgreSQL and Redis, plus separate Agents where task execution is needed. Administrator and member authentication remain independent. Server does not start Agent processes.

| Command                               | Result                                                                                  |
| ------------------------------------- | --------------------------------------------------------------------------------------- |
| `pnpm build:vogo`                     | Builds both frontends, embeds them in Server, and builds Agent templates in `dist/vogo` |
| `pnpm package:vogo`                   | Builds and creates a release archive                                                    |
| `pnpm run:vogo`                       | Builds and starts Server plus local Agent processes under `.dev`                        |
| `pnpm status:vogo` / `pnpm stop:vogo` | Inspects or stops only processes managed by the local launcher                          |

Production builds require the Agent base configuration and public Server CA. Agent templates receive tenant/environment enrollment information when downloaded from Agent Center. The local launcher handles development PKI and process ownership; production uses an external process supervisor and runtime configuration. Follow [unified build and deployment](scripts/vogo/README.md) and [Agent identity and deployment](apps/agent/README.md) for the complete resource, certificate and startup contract.

Generic `pnpm dev` and `pnpm build` operate on the wider Vben workspace. Use the product commands above for Vogo development and releases.

## Validation and development rules

```sh
pnpm --filter @vben/web-antd-vogo --filter @vben/portal run typecheck
pnpm test:unit
pnpm build:antd-vogo
pnpm build:portal
(cd apps/server && VOGO_RUN_DB_TESTS=0 VOGO_PG_INTEGRATION_DSN= VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test ./...)
```

The Go command above skips database integration tests. [Product CI](docs/vogo/standards/product-ci.md) documents the full suite, dedicated disposable PostgreSQL database, role/isolation assertions, embedded frontend validation, and Agent/script checks. Skipped database tests do not establish database correctness.

This project is developed as a new system: maintain one current contract, update callers directly, and remove obsolete implementations instead of keeping compatibility branches. Follow [AGENTS.md](AGENTS.md) and the [backend](docs/vogo/standards/backend-development.md), [frontend](docs/vogo/standards/frontend-development.md), and [database](docs/vogo/standards/database-development.md) development standards. The [architecture review and remediation tracker](docs/vogo/history/architecture-review-2026-09-27.md) distinguishes original findings from completed changes and remaining work.

## Upstream and license

The frontend framework and reference applications are based on [Vue Vben Admin](https://github.com/vbenjs/vue-vben-admin). Its [documentation](https://doc.vben.pro/) describes the upstream UI framework. Vogo's product commands and deployment contract are documented in this repository. Original attribution is retained in [LICENSE](LICENSE).
