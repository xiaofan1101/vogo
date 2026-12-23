# Vogo Task Agent

Vogo Task Agent is the standalone task executor for Task Center. It registers with the Agent gateway, requests durable assignments over its persistent task channel, renews leases, streams bounded log chunks, reports completion, and drains gracefully on `SIGTERM`.

## Run

Release builds validate [the shared YAML](manifest/config/config.example.yaml) and a single public Server root CA before packaging. Use a WSS address without credentials, query parameters or a fragment. Leave machine and Agent IDs out of this file. Treat all labels and settings as public. The build checks the decoded resources against the validated inputs.

Create the runtime environment and CA in Agent Center, then select that CA and certificate validity in Agent Configuration. Download the Task Agent for the required OS/architecture from the same page. Choose either a package with a one-time ticket (usable immediately after enrollment) or a package without one (the node remains `pending` until approved on the Agent Management page).

There is no runtime `-config` option. GoFrame resources inside the executable hold the immutable shared SaaS gateway address, public Server root CA and safe runtime defaults. A bounded footer appended by Server holds only the tenant ID, runtime environment and optional one-time ticket. On startup the Agent loads those two layers, then generates stable machine/Agent IDs, its private key, client certificate and node Bearer Token below its local data directory. It never sends its private key to Server.

```bash
./vogo-agent-task -version
./vogo-agent-task -health-check
./vogo-agent-task
```

The container image consumes a downloaded Linux binary instead of compiling source or mounting configuration. Put the download in an otherwise empty build context as `vogo-agent-task`, then run:

```bash
docker build \
  -f /path/to/vogo/agent/task/Dockerfile \
  -t vogo-agent-task /path/to/download-directory
docker run --read-only --tmpfs /tmp -v vogo-agent-data:/data/vogo/agent vogo-agent-task
```

The image runs as the unprivileged `agent` user. Persist `/data/vogo/agent`; it contains the shared machine ID, Task Agent ID, client key/certificate, Bearer Token, durable logs/completions, execution directories and script state. Future Agent types use sibling data directories while sharing the machine identity file.

The data directory is fixed and cannot be configured, like the Server's `/data/vogo`: release builds use `/data/vogo/agent` (`C:\ProgramData\vogo\agent` on Windows), development and test builds use `vogo/agent` below the run directory. `scripts/vogo/vogo.sh` marks release templates with `-ldflags "-X vogo-agent-client/config.buildMode=release"`.

On Windows, a release build creates the data directory with access for `SYSTEM`, `Administrators` and the account that runs the Agent only, because other local users could otherwise read the client key and Bearer Token. Every start checks it again. The Agent refuses to start when the directory belongs to or grants access to any other account, when it is a link or mount point, or when another account may replace it through `C:\ProgramData\vogo`. It never changes the permissions of an existing directory: an administrator has to correct them, or remove the directory so the Agent creates a new one (it then enrolls as a new node). Run the first start, including `-health-check`, with the account that will run the Agent, and run all Agent types on one host with the same account.

```
<data>/machine-id                  shared by every Agent type on the host
<data>/task/agent-id
<data>/task/credentials/           client certificate, private key, Bearer Token
<data>/task/logs/
<data>/task/spool/                 log buffer
<data>/task/completions/           completion buffer
<data>/task/workspace/<attempt>/   one directory per execution, removed afterwards and on startup
<data>/task/state/<type>/<script>/ kept between executions for scripts that need it
```

Before opening WebSockets, an Agent without usable credentials calls `POST /api/v1/agent/enroll` over TLS server authentication. It generates an ECDSA P-256 key and CSR locally; Server automatically creates the node and signs the certificate for the validity configured in the UI. The one-time ticket remains part of the downloaded executable, but Server-side atomic consumption makes it unusable after enrollment. An existing node may renew only with the same public key. When the certificate enters its renewal window, renewal occurs while the Agent remains running. The new certificate and node token are written atomically, then all six purpose connections reconnect and load the certificate from disk during their next TLS handshake; the process does not restart.

The public protocol is v1 and uses six independent WSS connections: `control`, `task`, `report`, `log`, `config`, and `diagnostic`, below `/api/v1/agent/ws/{channel}`. Every connection requires the bearer token plus a client certificate signed by the configured CA; its URI SAN must be `spiffe://vogo/tenant/<tenant-id>/environment/<environment-code>/machine/<machine-id>/agent/task/<agent-id>` so the tenant, runtime environment, machine, Agent type and Agent instance are cryptographically bound. Every request also sends `X-Agent-Tenant-ID`, `X-Agent-Environment`, and `X-Agent-Machine-ID`. The Agent refuses plaintext WS, omitted client credentials, disabled server verification, and TLS older than 1.3. All execution IDs and the monotonic lease token remain JSON strings, and the current lease token must match on start, renew, log, and completion calls.

The generic envelope is `{id,type,payload,error}`. A response reuses the request ID and has type `<request>.result`; a remote error is `{code,message,retryable}`. The concrete task messages are `report.{register,heartbeat,start,renew,complete}`, `task.poll`, `log.append`, `control.command.ack`, `config.get`, `diagnostic.report`, and the pushed `control.command`. Remote configuration is revisioned. The Task Agent currently hot-applies `diagnosticIntervalSeconds`, `maxConcurrency`, `handlers.{enabled,maxOutputBytes,killGraceSeconds}`, `http.{timeoutSeconds,maxResponseBytes,allowedCidrs}`, and `runtime.{maxExecutionSeconds,maxPayloadBytes}`. `handlers.enabled` is the list of enabled task types. Remote handler and runtime limits can only narrow the safety ceiling embedded in the binary; an update is validated and swapped as one unit. The environment `maxConcurrency` is the Server-wide dispatch ceiling across all Task Agents in that environment. One Agent uses the lower of that value and its packaged `agent.slots`, so remote configuration cannot expand local capacity. HTTP CIDRs are the deliberate Server-managed exception and replace the active CIDR list. Until the first valid remote configuration revision is applied, the Agent reports zero available slots and does not poll work. A later invalid or temporarily unavailable revision leaves the last valid policy active.

Remote configuration carries no secrets. Encrypted task parameters belong to each task: Server stores them with envelope encryption, decrypts them when it dispatches an attempt and sends them inside that attempt's start command over mTLS. The Agent keeps them in memory only; the start command names them (`secretParams` for scripts, `secretHeaders` for HTTP) so every occurrence of their values in output, logs and error text is replaced with `******` before it reaches the local spool. A script that encodes or splits a value before printing it defeats that mask. Task Agent contains no cloud KMS SDK or cloud credential configuration.

Server URL, CA/TLS, tenant/environment/machine/Agent identity, the data directory and `scripts` are immutable. A remote update that attempts to change one is rejected without partially mutating the running policy; changing these fields requires a newly packaged Agent or process restart, as appropriate. The Agent validates the registration timing response and renews leases no less frequently than one third of the server-provided lease TTL. `agent.slots` must be between 1 and 1000. This matches the heartbeat and lease renewal batch boundary so every active task can always be reported and renewed. The server also advertises its effective log-chunk byte limit at registration; the Agent fails startup if `agent.logChunkBytes` exceeds it. The protocol ceiling is 65536 bytes.

Task output is coalesced before it becomes a log chunk: a full `agent.logChunkBytes` chunk is spooled immediately, and a shorter remainder is spooled after at most 200ms, on a stdout/stderr switch, or when the task ends. Each chunk is charged its bytes plus a fixed 256-byte overhead against the Server's 10 MiB per-attempt budget, and only chunks that reached the local spool are charged.

Logs and completion callbacks are persisted below `<data>/task` before delivery. Temporary network/server failures retain log batches for retry. A log batch that the server permanently rejects is moved to the permission-protected `spool-dead-letter` directory and counted in a warning, so it cannot block later logs indefinitely. Completion callbacks remain in a separate persistent, backoff-based outbox across temporary failures; only permanently rejected or corrupt entries move to its protected dead-letter directory.

While the tenant is in maintenance (backup, restore) the Server refuses every message with the retryable error code `50003` (`CodeTenantMaintenance`). The Agent then retries every 5 seconds without backing off: registration waits instead of failing the start, a claimed task waits for its start acknowledgement before running (its timeout then counts from the accepted start), a refused renewal keeps running tasks instead of cancelling them when the local lease runs out, and a completion stays in the outbox without counting as a failure. The Server extends running attempts' leases when maintenance ends, so the queued completion is accepted once.

`agent.completionMaxBytes` is a backpressure threshold, not an eviction limit: pending completion callbacks are never silently deleted, and the Agent reports zero available slots and stops requesting new work while the threshold is reached. Already running tasks may temporarily exceed it while persisting their terminal result. `agent.deadLetterMaxBytes` bounds each protected log and completion dead-letter directory by removing the oldest inspection artifacts.

## Handlers and isolation

Task types are `http`, `python` and `go`. Server never sends commands or code. `python` and `go` only run the built-in scripts compiled into this binary: Python scripts in `scripts/python/<name>.py` with a description `<name>.json` (embedded with `embed`), Go scripts in `scripts/gotask/<name>.go` registered in `init`. The description lists the parameters (name, type, required, length, range, allowed values, format) and a timeout. At registration the Agent reports the catalog (type, name, description, parameters and the SHA-256 of each Python script) to Server. `scripts.enabled` (`type/name` entries) narrows the catalog locally; Server cannot widen it.

A start command is `{"script":"<name>","params":{...},"secretParams":["<name>"]}`. The Agent decodes it strictly (unknown fields, trailing data and undeclared parameters are rejected), checks the script is built in and enabled, validates every parameter against the description, and only then creates `<data>/task/workspace/<attempt>`.

- Python runs as `<scripts.python.interpreter> -I -B <workspace>/<name>.py`. The interpreter must be an absolute path to an executable (default `/usr/bin/python3`, `PATH` is never searched); startup and `-health-check` fail when it is unavailable. The script reads one JSON document from stdin: `script`, `params`, `shard {index,total}`, `execution {executionId,jobId,attemptId,attemptNo}`, `workDir` and `stateDir`. Its environment is only `PATH=/usr/local/bin:/usr/bin:/bin`, `LANG=C.UTF-8`, `TZ=UTC` and `HOME`/`TMPDIR` pointing to the execution directory; nothing is inherited from the Agent. The process group is killed on timeout or cancellation.
- Go scripts run inside the Agent process with the validated parameters. A panic fails only that execution. A function that ignores cancellation is reported as timed out after `handlers.killGrace` so the slot is released; its later output is dropped and its execution directory is removed when it returns (or on the next start).

The HTTP handler blocks loopback, private, link-local, metadata, documentation, benchmarking, and other special-use networks on both URL validation and socket dial. Deliberate internal targets must be listed in `http.allowedCidrs`.

Built-in scripts still run with the Agent OS user's access to files, devices and networks. Run the Agent as a dedicated, unprivileged user in a container with only its data directory mounted; scripts must validate their own parameters, and Go scripts can read Agent process memory, so both go through code review.

## Diagnostics

The independent diagnostic channel periodically reports process CPU, RSS and heap memory, free disk space, goroutines, GC pause, open file descriptors, running tasks, queue depth, durable spool/outbox/dead-letter state, reconnects, WebSocket RTT and per-handler counters. Reports contain no bearer tokens, certificate keys, task payloads, environment variables or log contents. The collection interval is controlled by the runtime-environment Task Agent configuration; Server applies a separate retention period and bounded cleanup. `queueDepth` is the live sum of WebSocket outbound/pending/push queues, mapped control commands and pending command acknowledgements, without the task long poll, which stays open while the Agent is idle; durable log and completion queues remain in their dedicated fields. Handler metrics include run, success/failure and total/maximum duration counters. CPU, process RSS, disk, open-FD and WebSocket RTT values are optional: when a platform or the current sampling point cannot provide one, the numeric field is omitted and its JSON field name is included in `unavailableMetrics` instead of fabricating zero. WebSocket RTT is measured on the `control` connection only: Server handles one message at a time per connection, so a Ping on `task` waits for the current long poll to return.

Malformed control payloads and unexpected control message types are recorded through the same GoFrame rolling logger as transport, TLS/enrollment and remote configuration failures. A syntactically valid envelope receives a sanitized failed command ACK; raw payloads and secret values are never logged. Invalid JSON that has no trustworthy envelope/command ID is logged and the affected connection is re-established, but cannot be acknowledged safely.

HTTP handlers expose the authoritative zero-based shard coordinates as `X-Vogo-Shard-Index` and `X-Vogo-Shard-Total`; task headers cannot override them. Scripts receive them in the stdin `shard` object (Python) or `GoInput` (Go). A non-sharded task receives index `0` and total `1`.
