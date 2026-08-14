# Vogo Task Agent

Vogo Task Agent is the standalone task executor for Task Center. It registers
with the Agent gateway, requests durable assignments over its persistent task
channel, renews leases, streams bounded log chunks, reports completion, and
drains gracefully on `SIGTERM`.

## Run

Copy `manifest/config/config.example.yaml` to a private configuration file.
Create the runtime environment and CA in Agent Management, then select that CA
and the certificate validity in Agent Configuration. For unattended approved
enrollment, issue a one-time ticket and mount it as the 0600
`enrollmentTokenFile`. If no ticket is mounted, the Agent registers as
`pending` and an administrator must approve it on the Agent Nodes page. The configured
client key, client certificate, and node Bearer Token paths are output paths on
first startup; the Agent creates them automatically and never sends its private
key to Server. Never commit runtime credentials.

```bash
go run . -config manifest/config/config.yaml
go run . -version
go run . -config manifest/config/config.yaml -health-check
```

The container image creates `/app/data/task/workspace` for the unprivileged
`agent` user. Container deployments should persist `/app/data` and set
`agent.dataDir: /app/data/task`, `agent.machineIdFile: /app/data/machine-id`, and
`agent.idFile: /app/data/task/agent-id`. Omit `handlers.workspaceRoot` or set it
to `/app/data/task/workspace`, and mount only the intended task volume there.
Future Agent types can use sibling data directories while sharing the same
machine identity file.

Before opening WebSockets, an Agent without usable credentials calls
`POST /api/v1/agent/enroll` over TLS server authentication. It generates an
ECDSA P-256 key and CSR locally; Server automatically creates the node and signs
the certificate for the validity configured in the UI. After successful use,
the Agent removes a writable ticket file; a read-only image/Secret mount may
retain the file, but Server-side atomic consumption makes it unusable. An existing node may
renew only with the same public key. When the certificate enters its renewal
window, renewal occurs on the next Agent startup.

The public protocol is v1 and uses six independent WSS connections:
`control`, `task`, `report`, `log`, `config`, and `diagnostic`, below
`/api/v1/agent/ws/{channel}`. Every connection requires the bearer token plus a
client certificate signed by the configured CA; its URI SAN must be
`spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/machine/<machine-id>/agent/task/<agent-id>`
so the tenant, runtime environment, machine, Agent type and Agent instance are
cryptographically bound. Every request also sends `X-Agent-Tenant-ID`,
`X-Agent-Environment`, and `X-Agent-Machine-ID`.
The Agent refuses plaintext WS, omitted client credentials, disabled server
verification, and TLS older than 1.3. All execution IDs and the monotonic lease
token remain JSON strings, and the current lease token must match on start,
renew, log, and completion calls.

The generic envelope is `{id,type,payload,error}`. A response reuses the request
ID and has type `<request>.result`; a remote error is
`{code,message,retryable}`. The concrete task messages are
`report.{register,heartbeat,start,renew,complete}`, `task.poll`, `log.append`,
`control.command.ack`, `config.get`, `diagnostic.report`, and the pushed
`control.command`. Remote configuration is revisioned. The Task Agent currently
applies `diagnosticIntervalSeconds` dynamically and retains the complete current
remote settings snapshot for Agent-specific consumers. Sensitive values are
decrypted by Server before this response; Task Agent contains no cloud KMS SDK
or cloud credential configuration. Execution and security settings still
require an explicit local consumer or a local configuration change and restart.
The Agent validates the registration timing response and renews leases no less
frequently than one third of the server-provided lease TTL.
`agent.slots` must be between 1 and 1000. This matches the heartbeat and lease
renewal batch boundary so every active task can always be reported and renewed.
The server also advertises its effective log-chunk byte limit at registration;
the Agent fails startup if `agent.logChunkBytes` exceeds it. The protocol ceiling
is 65536 bytes.

Logs and completion callbacks are persisted below `agent.dataDir` before
delivery. Temporary network/server failures retain log batches for retry. A log
batch that the server permanently rejects is moved to the permission-protected
`spool-dead-letter` directory and counted in a warning, so it cannot block later
logs indefinitely. Completion callbacks remain in a separate persistent,
backoff-based outbox across temporary failures; only permanently rejected or
corrupt entries move to its protected dead-letter directory.

`agent.completionMaxBytes` is a backpressure threshold, not an eviction limit:
pending completion callbacks are never silently deleted, and the Agent reports
zero available slots and stops requesting new work while the threshold is
reached. Already running tasks may temporarily exceed it while persisting their
terminal result. `agent.deadLetterMaxBytes` bounds each protected log and
completion dead-letter directory by removing the oldest inspection artifacts.

## Handlers and isolation

`command`, `shell`, `python`, `nodejs`, `php`, `powershell`, and `http` handlers
are implemented. A handler should only be enabled when its runtime exists.
The stock image intentionally omits PowerShell; install `pwsh` in a derived
image before enabling it.

Startup and `-health-check` resolve every enabled fixed script runtime and fail
when it is unavailable. The `command` handler may only be enabled with a
non-empty `handlers.allowedCommands`; otherwise configuration validation fails
and the Agent does not advertise that capability. Startup also resolves every
allowlisted executable, so the command capability is not advertised when a
configured system executable is unavailable. Task-workspace-relative programs
are not a supported allowlist form; use an executable name on `PATH` or a fixed
absolute path.

For POSIX shell tasks, the Agent reserves `$0` as `vogo-task`; task arguments
are exposed from `$1` onward without dropping the first argument.

The HTTP handler blocks loopback, private, link-local, metadata, documentation,
benchmarking, and other special-use networks on both URL validation and socket
dial. Deliberate internal targets must be listed in `http.allowedCidrs`.

Script handlers execute scheduler-supplied code and therefore require a trusted
Task Agent configuration in the selected runtime environment plus OS/container
isolation. Run the Agent as a dedicated,
unprivileged user in a container with only a dedicated workspace mounted.
`handlers.workspaceRoot` defaults to `<agent.dataDir>/workspace`. An empty task
directory uses that root; a non-empty task directory must be relative, already
exist below the root, and still resolve below it after symbolic links are
evaluated. Absolute paths, parent traversal, missing directories, and symlink
escapes are rejected. The Agent creates the workspace root but does not create
task-selected child directories.

Working-directory confinement only controls the process start directory. Task
code can still access paths, devices, credentials, and networks permitted to
the Agent OS user/container. The Agent kills the process group on timeout or
cancellation, but this is not a complete sandbox; keep container/filesystem,
network, runtime, and credential isolation in place.

## Diagnostics

The independent diagnostic channel periodically reports process CPU, RSS and
heap memory, free disk space, goroutines, GC pause, open file descriptors,
running tasks, queue depth, durable spool/outbox/dead-letter state, reconnects,
WebSocket RTT and per-handler counters. Reports contain no bearer tokens,
certificate keys, task payloads, environment variables or log contents. The
collection interval is controlled by the runtime-environment Task Agent
configuration; Server applies a separate retention period and bounded cleanup.

The `command` handler is default-deny: it rejects every binary unless
`handlers.allowedCommands` contains the exact command name or path. Script
handlers only invoke their fixed runtime. Dangerous loader/hook environment
variables are removed from child processes. Child processes inherit only a
small runtime allowlist such as `PATH`, locale, time-zone, temporary-directory,
and platform shell variables; Agent credentials, cloud credentials, database
URLs, and other unrelated parent-process variables are not inherited. A task
may pass its own business environment variables explicitly, but cannot override
reserved `VOGO_AGENT_*`, `VOGO_TASK_*`, or loader/hook variables. Process
handlers expose the authoritative zero-based shard coordinates as
`VOGO_TASK_SHARD_INDEX` and `VOGO_TASK_SHARD_TOTAL`. HTTP handlers expose the
same values as `X-Vogo-Shard-Index` and `X-Vogo-Shard-Total`; task headers
cannot override them. A non-sharded task receives index `0` and total `1`.
