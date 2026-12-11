# Vogo Agents

`apps/agent` is the independently built and deployed Agent workspace. Each Agent type has its own directory, Go module, binary, configuration and image; new Agent types are added as siblings of `task`, not embedded in Vogo Server.

```text
apps/agent/
├── bundle/ # bounded executable-footer codec shared by Server and Agents
├── client/ # reusable mTLS, multi-channel WebSocket client and wire envelope
└── task/   # GoFrame Task Center executor (vogo-agent-task)
```

`go.work` connects the modules for local development. Production artifacts stay independent: Server does not embed or start an Agent, and an Agent can be released or scaled without releasing Server.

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

Concrete Agents adapt the shared transport logger to GoFrame. Connection, protocol, enrollment, certificate-renewal and third-party execution errors are therefore written to the configured rolling Agent logs with their original error chain, while credentials, task payloads and secret values are excluded.

## Gateway topology

Every Server node of an environment runs the Agent gateway, and every Agent keeps the single gateway URL embedded at release time. With several Server nodes, put a layer-4 (TCP, TLS passthrough) load balancer in front of them so the mTLS handshake still terminates on a Server node, and make it preserve the client source address: otherwise every Agent appears to come from the load balancer and the per-source handshake limit throttles all of them together.

The six channels of one Agent may land on different Server nodes; no stickiness is needed because tasks, leases, commands, configuration, logs and profiling all go through PostgreSQL or Redis. Each Server node writes its live connections to Redis every 5 seconds (they expire after 15 seconds), and Agent Management lists the connections of every Server node that holds a valid lease. Disabling, deleting or re-certifying an Agent disconnects it on every node through Redis pub/sub, with the per-heartbeat re-authentication as the fallback. A stopping Server node first stops accepting connections and then closes its existing ones over 5 seconds, so the Agents move to the other nodes gradually. See `docs/vogo/design/2026-12-12-agent-gateway-multi-node.md`.

## Develop and build

```bash
cd apps/agent
go test ./bundle/... ./client/... ./task/...
go test -race ./bundle/... ./client/... ./task/...
go vet ./bundle/... ./client/... ./task/...
```

Use `scripts/vogo/vogo.sh build` to create resource-packed Agent templates. The Server exposes those templates through the authenticated Agent Center download flow; a raw `go build ./task` output deliberately cannot start because it contains neither trusted resources nor a tenant footer.

See `task/README.md` for Task Agent execution, durable delivery, diagnostics and runtime isolation details.
