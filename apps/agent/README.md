# Vogo Agents

`apps/agent` is the independently built and deployed Agent workspace. Each
Agent type has its own directory, Go module, binary, configuration and image;
new types should be added as siblings of `task`, not folded into Vogo Server.

```text
apps/agent/
├── client/ # reusable mTLS, multi-channel WebSocket client and wire envelope
└── task/  # Task Center executor (vogo-agent-task)
```

`go.work` connects the local modules for development. Production artifacts stay
independent: Server does not embed or start an Agent, and an Agent can be
released or scaled without releasing Server.

The live connection registry currently belongs to one Server process. This
release therefore supports one dedicated Agent gateway endpoint: enable the
gateway listener on one Server node and point every Agent at that stable
endpoint. The Agent Management page shows that gateway node only. Do not put
the four end-to-end mTLS connections behind a generic multi-node load balancer:
an L4 balancer cannot inspect `X-Agent-ID`, while ordinary L7 TLS termination
would replace the Agent certificate verified by Server. Active-active Agent
gateway HA requires a shared Redis/NATS connection directory plus cross-node
message forwarding, or a purpose-built mTLS-aware gateway that preserves the
verified Agent identity; neither is included in this release.

## Connection model

Every Agent connects outbound to the dedicated Agent gateway over WSS with
mandatory mutual TLS and a bearer enrollment token. The client certificate URI
SAN must be
`spiffe://vogo/tenant/<tenant-id>/agent/<agent-type>/<agent.id>`; tenant and
Agent-type qualification is mandatory because Agent IDs are unique only inside
a tenant and Agent types have independent handlers.
Protocol v3 opens one independently reconnecting
WebSocket for each purpose:

| Channel | Direction | Purpose |
| --- | --- | --- |
| `control` | Server → Agent, ACK back | drain, resume and task cancellation |
| `task` | request/response | task assignment polling |
| `report` | Agent → Server | registration, heartbeat, lease and completion |
| `log` | Agent → Server | bulk execution logs |

Each channel has its own bounded queue, read/write loop, ping/pong health check,
and jittered reconnect backoff. Log congestion or reconnects therefore do not
occupy the control connection. The endpoints are
`/api/v1/agent/ws/{control|task|report|log}` and use the headers
`Authorization`, `X-Agent-ID`, `X-Agent-Type`, and
`X-Agent-Protocol-Version: 3`.

Protocol v3 is a breaking cutover from the removed HTTP Agent endpoints. Before
enabling the WSS gateway, drain every legacy Agent and recreate any record whose
ID does not match `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`; credential rotation
cannot rename an existing Agent. Server and Task Agent must be upgraded
together for this cutover.

## Develop and build

```bash
cd apps/agent
go test ./client/... ./task/...
mkdir -p ../../dist/agents
go build -o ../../dist/agents/vogo-agent-task ./task
docker build -f task/Dockerfile -t vogo-agent-task .
```

See `task/README.md` for task execution, durable log/completion delivery and
runtime isolation details.
