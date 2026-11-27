# Vogo Task Agent

Vogo Task Agent is the standalone task executor for Task Center. It registers
with the Agent gateway, requests durable assignments over its persistent task
channel, renews leases, streams bounded log chunks, reports completion, and
drains gracefully on `SIGTERM`.

## Run

Create the runtime environment and CA in Agent Center, then select that CA
and certificate validity in Agent Configuration. Download the Task Agent for
the required OS/architecture from the same page. Choose either a package with a
one-time ticket (usable immediately after enrollment) or a package without one
(the node remains `pending` until approved on the Agent Management page).

There is no runtime `-config` option. GoFrame resources inside the executable
hold the immutable shared SaaS gateway address, public Server root CA and safe
runtime defaults. A bounded footer appended by Server holds only the tenant ID,
runtime environment and optional one-time ticket. On startup the Agent loads
those two layers, then generates stable machine/Agent IDs, its private key,
client certificate and node Bearer Token below its local data directory. It
never sends its private key to Server.

```bash
./vogo-agent-task -version
./vogo-agent-task -health-check
./vogo-agent-task
```

The container image consumes a downloaded Linux binary instead of compiling
source or mounting configuration. Put the download in an otherwise empty build
context as `vogo-agent-task`, then run:

```bash
docker build \
  -f /path/to/vogo/apps/agent/task/Dockerfile \
  -t vogo-agent-task /path/to/download-directory
docker run --read-only --tmpfs /tmp -v vogo-agent-data:/app/data vogo-agent-task
```

The image runs as the unprivileged `agent` user. Persist `/app/data`; it contains
the shared machine ID, Task Agent ID, client key/certificate, Bearer Token,
durable logs/completions and workspace. Future Agent types use sibling data
directories while sharing the machine identity file.

Before opening WebSockets, an Agent without usable credentials calls
`POST /api/v1/agent/enroll` over TLS server authentication. It generates an
ECDSA P-256 key and CSR locally; Server automatically creates the node and signs
the certificate for the validity configured in the UI. The one-time ticket
remains part of the downloaded executable, but Server-side atomic consumption
makes it unusable after enrollment. An existing node may renew only with the
same public key. When the certificate enters its renewal window, renewal occurs
while the Agent remains running. The new certificate and node token are written
atomically, then all six purpose connections reconnect and load the certificate
from disk during their next TLS handshake; the process does not restart.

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
hot-applies `diagnosticIntervalSeconds`, `maxConcurrency`,
`handlers.{enabled,allowedCommands,maxOutputBytes,killGraceSeconds}`,
`http.{timeoutSeconds,maxResponseBytes,allowedCidrs}`, and
`runtime.{maxExecutionSeconds,maxPayloadBytes,maxArguments,maxEnvironmentVariables}`.
`handlers.enabled` is the list of enabled handler names. Remote handler,
command and runtime limits can only narrow the safety ceiling embedded in the
binary; an update is validated and swapped as one unit. The environment
`maxConcurrency` is the Server-wide dispatch ceiling across all Task Agents in
that environment. One Agent uses the lower of that value and its packaged
`agent.slots`, so remote configuration cannot expand local capacity. HTTP CIDRs
are the deliberate Server-managed exception and replace the active CIDR list.
Until the first valid remote configuration revision is applied, the Agent
reports zero available slots and does not poll work. A later invalid or
temporarily unavailable revision leaves the last valid policy active.

Server-decrypted runtime secrets arrive only in the reserved
`__vogoRuntimeSecrets` object. They stay in handler memory and are removed from
the observable remote-settings snapshot. A process payload references them as
`secretEnv: {"ENV_NAME":"secret-key"}`; an HTTP payload uses
`secretHeaders: {"Authorization":"secret-key"}`. Secret values are never
written by the configuration, diagnostic or error-logging paths. Trusted task
code can read an explicitly mapped secret and could itself print or return it,
so task definitions and log/result access remain security boundaries. Task
Agent contains no cloud KMS SDK or cloud credential configuration.

Server URL, CA/TLS paths, tenant/environment/machine/Agent identity, data,
workspace, spool/completion and logger paths are immutable. A remote update
that attempts to change one is rejected without partially mutating the running
policy; changing these fields requires a newly packaged Agent or process
restart, as appropriate.
The Agent validates the registration timing response and renews leases no less
frequently than one third of the server-provided lease TTL.
`agent.slots` must be between 1 and 1000. This matches the heartbeat and lease
renewal batch boundary so every active task can always be reported and renewed.
The server also advertises its effective log-chunk byte limit at registration;
the Agent fails startup if `agent.logChunkBytes` exceeds it. The protocol ceiling
is 65536 bytes.

Task output is coalesced before it becomes a log chunk: a full
`agent.logChunkBytes` chunk is spooled immediately, and a shorter remainder is
spooled after at most 200ms, on a stdout/stderr switch, or when the task ends.
Each chunk is charged its bytes plus a fixed 256-byte overhead against the
Server's 10 MiB per-attempt budget, and only chunks that reached the local spool
are charged.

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
`queueDepth` is the live sum of WebSocket outbound/pending/push queues, mapped
control commands and pending command acknowledgements; durable log and
completion queues remain in their dedicated fields. Handler metrics include
run, success/failure and total/maximum duration counters. CPU, process RSS,
disk, open-FD and WebSocket RTT values are optional: when a platform or the
current sampling point cannot provide one, the numeric field is omitted and
its JSON field name is included in `unavailableMetrics` instead of fabricating
zero.

Malformed control payloads and unexpected control message types are recorded
through the same GoFrame rolling logger as transport, TLS/enrollment and remote
configuration failures. A syntactically valid envelope receives a sanitized
failed command ACK; raw payloads and secret values are never logged. Invalid
JSON that has no trustworthy envelope/command ID is logged and the affected
connection is re-established, but cannot be acknowledged safely.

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
