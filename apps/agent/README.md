# Vogo Agent

Vogo Agent is the outbound-only task executor for Task Center. It registers with
the server, sends heartbeats, long-polls durable assignments, renews leases,
streams bounded log chunks, reports completion, and drains gracefully on
`SIGTERM`.

## Run

Copy `manifest/config/config.example.yaml` to a private configuration file and
mount the bearer token and optional mTLS files separately. Never commit runtime
credentials.

```bash
go run . -config manifest/config/config.yaml
go run . -version
go run . -config manifest/config/config.yaml -health-check
```

The container image creates `/app/data/workspace` for the unprivileged `agent`
user. Container deployments should set `agent.dataDir: /app/data` (and either
omit `handlers.workspaceRoot` or set it to `/app/data/workspace`) and mount only
the intended task volume there.

The public protocol uses `/api/v1/job/v1/agent/{register,heartbeat,poll,start,renew,logs,complete,command}`.
The required `X-Agent-Protocol-Version` is `2`; the URL keeps `job/v1` for
deployment compatibility, while the header is the strict compatibility gate.
All execution IDs and the monotonic lease token are JSON strings. Mutating
requests carry an `Idempotency-Key`; the current lease token must match on
start, renew, log, and completion calls.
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
zero available slots and stops polling for new work while the threshold is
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
executor group plus OS/container isolation. Run the Agent as a dedicated,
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
