# Vogo Agents

`apps/agent` is the independently built and deployed Agent workspace. Each
Agent type has its own directory, Go module, binary, configuration and image;
new Agent types are added as siblings of `task`, not embedded in Vogo Server.

```text
apps/agent/
├── client/ # reusable mTLS, multi-channel WebSocket client and wire envelope
└── task/   # Task Center executor (vogo-agent-task)
```

`go.work` connects the modules for local development. Production artifacts stay
independent: Server does not embed or start an Agent, and an Agent can be
released or scaled without releasing Server.

## Identity and connections

Every Agent belongs to exactly one tenant runtime environment and connects
outbound to the dedicated Agent gateway over WSS. Each connection requires an
enrollment Bearer Token and a TLS 1.3 client certificate whose URI SAN is:

`spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/agent/<agent-type>/<agent-id>`

Protocol v4 opens six independently reconnecting WebSockets:

| Channel | Purpose |
| --- | --- |
| `control` | commands and acknowledgements |
| `task` | task assignment polling |
| `report` | registration, heartbeat, lease and completion |
| `log` | execution log upload |
| `config` | versioned remote configuration |
| `diagnostic` | runtime performance diagnostics |

Each channel owns a bounded queue, read/write loop, ping/pong check and jittered
reconnect backoff. The endpoints are
`/api/v1/agent/ws/{control|task|report|log|config|diagnostic}` and use
`Authorization`, `X-Agent-ID`, `X-Agent-Type`, `X-Agent-Environment`, and
`X-Agent-Protocol-Version: 4`.

Runtime environments, Agent nodes, CA material, client certificates, remote
configuration and diagnostics are managed in the Agent Management UI. CA
private keys are write-only through the UI and AES-GCM encrypted in the Server
database. Sensitive Agent settings, cloud KMS ciphertext, and cloud
authentication methods are also configured in that UI. Cloud SDKs run only in
Server: Agents receive the decrypted runtime value over the mTLS `config`
channel and never receive KMS credentials or ciphertext. Runtime secrets must
never be committed to this workspace.

## Gateway topology

The live connection registry currently belongs to one Server process. Enable
the Agent gateway on one dedicated Server node and point every Agent at that
stable endpoint. The Agent Management page shows connections held by that
gateway only. Active-active gateway HA requires a shared connection directory
and cross-node message forwarding, or an mTLS-aware gateway that preserves the
verified Agent identity; neither is included in this release.

## Develop and build

```bash
cd apps/agent
go test ./client/... ./task/...
go test -race ./client/... ./task/...
go vet ./client/... ./task/...
mkdir -p ../../dist/agents
go build -o ../../dist/agents/vogo-agent-task ./task
docker build -f task/Dockerfile -t vogo-agent-task .
```

See `task/README.md` for Task Agent execution, durable delivery, diagnostics and
runtime isolation details.
