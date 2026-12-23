# Vogo Agents

`agent` is the independently built and deployed Agent workspace. Each Agent type has its own directory, Go module, binary, configuration and image; new Agent types are added as siblings of `task`, not embedded in Vogo Server.

```text
agent/
├── bundle/     # bounded executable-footer codec shared by Server and Agents
├── scriptspec/ # script declaration format shared by Server and the Task Agent
├── hostdisk/   # disk partitions of the host machine, shared by Server and Agents
├── client/     # everything that is the same for every Agent type (library, no binary)
└── task/       # GoFrame Task Center executor (vogo-agent-task)
```

`go.work` connects the modules for local development. Production artifacts stay independent: Server does not embed or start an Agent, and an Agent can be released or scaled without releasing Server.

## Shared code and new Agent types

`client` holds the code that does not depend on what an Agent does. A concrete Agent imports it and adds its own work.

| Package                    | Purpose                                                                                                                        |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `identity`                 | tenant, environment, machine, type and Agent ID; certificate identity check; persistent IDs                                    |
| `config`                   | embedded base configuration and tenant footer, Server/TLS/logger settings, data directory layout, release template preparation |
| `datadir`                  | Windows access control for the data directory, checked on every release start                                                  |
| `gateway`                  | first enrollment, certificate renewal, the six connections and the `control`, `config` and `diagnostic` calls                  |
| `control`                  | command loop, acknowledgements and performance profiling requests                                                              |
| `remoteconfig`             | revisioned configuration polling and typed setting readers                                                                     |
| `diagnostic`               | process and host metrics (CPU, memory, disk partitions) and periodic reports                                                   |
| `profiling`                | pprof collection and chunked upload                                                                                            |
| `logging`, `logging/gflog` | logger contract and its GoFrame implementation                                                                                 |
| `transport`, `protocol`    | multi-channel WebSocket transport, envelope and the messages shared by every type                                              |

The boundary follows the channels. Messages on `control`, `config` and `diagnostic` are identical for every type and live in `client`. Messages on `report`, `task` and `log` carry slots, leases and execution output, so they stay in `task`, including registration and heartbeat.

A new Agent type is a sibling directory with its own module and `main.go`. It reuses `client` as follows (`task` is the working example):

1. Load configuration: `config.ReadEmbedded`, `Embedded.DecodeBase`, `config.NewPaths(root, "<type>")`, `Paths.ResolveIdentity`, `config.ConfigureGoFrame`.
2. Connect: `gateway.WaitForCredentials`, then `gateway.New`. Embed the returned client and send the type's own messages with `Call`.
3. Run `control.NewDispatcher` with a command handler, `remoteconfig.NewSyncer` with a function that validates and applies settings, and `diagnostic.NewReporter` with a function that adds the type's own figures.
4. Provide `cmd/prepare-template` (`config.StageTemplate`) and `internal/packed` with `TestEmbeddedAgentTemplate`, so `scripts/vogo/vogo.sh` can build its template.

Server currently issues packages, registers nodes and routes work only for the `task` type, so a second type also needs Server changes.

## Identity and connections

Every Agent belongs to exactly one tenant runtime environment and connects outbound to the dedicated Agent gateway over WSS. A host has one stable `machineId`, shared by all Agent types on that host; every concrete Agent instance has a separate stable `agentId`. Both are generated into local identity files on first start. Install different Agent-type binaries under the same installation root so their embedded relative paths resolve to the shared `data/machine-id` and type-specific data directories. Multiple instances of one Agent type must use isolated installation/data directories so they do not share credentials or an `agentId`.

The release build packs one immutable base configuration and the public Server root CA into every Agent template with GoFrame resources. The shared SaaS Agent gateway URL therefore does not vary per tenant. An administrator downloads an environment-specific executable from Agent Center; Server appends only the tenant ID, runtime environment code and optional one-time enrollment ticket to the template footer. The Agent reads embedded resources first and that footer second, then creates its machine ID, Agent ID and long-lived credentials in its local data directory. A template without a valid footer fails closed.

On first startup, the Agent generates its ECDSA P-256 private key locally and submits only a CSR. A valid one-time enrollment ticket makes the new node usable immediately. Without a ticket the node and certificate are still created, but the identity stays `pending` until an administrator explicitly approves it in Agent Management. Server signs the client certificate with the CA and validity selected in Agent Configuration and returns a node-specific Bearer Token. Every WebSocket then requires that token and the TLS 1.3 client certificate whose URI SAN is:

`spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/machine/<machine-id>/agent/<agent-type>/<agent-id>`

Do not clone an environment-specific binary containing a ticket across hosts. Download one ticketed binary per pre-approved instance, or download a package without a ticket and approve each resulting pending node in the UI. A consumed ticket cannot activate another machine/Agent identity.

Protocol v1 opens six independently reconnecting WebSockets:

| Channel      | Purpose                                       |
| ------------ | --------------------------------------------- |
| `control`    | commands and acknowledgements                 |
| `task`       | task assignment polling                       |
| `report`     | registration, heartbeat, lease and completion |
| `log`        | execution log upload                          |
| `config`     | versioned remote configuration                |
| `diagnostic` | runtime performance diagnostics               |

Each channel owns a bounded queue, read/write loop, ping/pong check and jittered reconnect backoff. The endpoints are `/api/v1/agent/ws/{control|task|report|log|config|diagnostic}` and use `Authorization`, `X-Agent-Tenant-ID`, `X-Agent-Machine-ID`, `X-Agent-ID`, `X-Agent-Type`, `X-Agent-Environment`, and `X-Agent-Protocol-Version: 1`. Before certificate expiry, a running Agent renews with its existing local key, atomically replaces the certificate/token, and forces all six connections to perform a new mTLS handshake. No process restart is required.

Runtime environments, enrollment settings, Agent nodes, CA material, client certificates, remote configuration and diagnostics are managed in the Agent Center UI. CA private keys are write-only through the UI and AES-GCM encrypted in the Server database. Sensitive Agent settings, cloud KMS ciphertext, and cloud authentication methods are also configured in that UI. Cloud SDKs run only in Server: Agents receive the decrypted runtime value over the mTLS `config` channel and never receive KMS credentials or ciphertext. Runtime secrets must never be committed to this workspace.

Agents log through GoFrame (`client/logging/gflog`). Connection, protocol, enrollment, certificate-renewal and third-party execution errors are therefore written to the configured rolling Agent logs with their original error chain, while credentials, task payloads and secret values are excluded.

## Gateway topology

Every Server node of an environment runs the Agent gateway, and every Agent keeps the single gateway URL embedded at release time. With several Server nodes, put a layer-4 (TCP, TLS passthrough) load balancer in front of them so the mTLS handshake still terminates on a Server node, and make it preserve the client source address: otherwise every Agent appears to come from the load balancer and the per-source handshake limit throttles all of them together.

The six channels of one Agent may land on different Server nodes; no stickiness is needed because tasks, leases, commands, configuration, logs and profiling all go through PostgreSQL or Redis. Each Server node writes its live connections to Redis every 5 seconds (they expire after 15 seconds), and Agent Management lists the connections of every Server node that holds a valid lease. Disabling, deleting or re-certifying an Agent disconnects it on every node through Redis pub/sub, with the per-heartbeat re-authentication as the fallback. A stopping Server node first stops accepting connections and then closes its existing ones over 5 seconds, so the Agents move to the other nodes gradually. See `docs/vogo/design/2026-12-12-agent-gateway-multi-node.md`.

## Develop and build

```bash
cd agent
go test ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
go test -race ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
go vet ./bundle/... ./client/... ./hostdisk/... ./scriptspec/... ./task/...
```

Use `scripts/vogo/vogo.sh build` to create resource-packed Agent templates. The Server exposes those templates through the authenticated Agent Center download flow; a raw `go build ./task` output deliberately cannot start because it contains neither trusted resources nor a tenant footer.

See `task/README.md` for Task Agent execution, durable delivery, diagnostics and runtime isolation details.
