package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"vogo-task-agent/internal/completion"
	"vogo-task-agent/internal/executor"
	"vogo-task-agent/internal/protocol"
	"vogo-task-agent/internal/spool"
)

const (
	maxLogUploadPayloadBytes  = 3 * 1024 * 1024
	defaultDiagnosticInterval = 30 * time.Second
	configurationPollInterval = 5 * time.Second
)

type API interface {
	Register(context.Context, protocol.RegisterRequest) (protocol.RegisterResponse, error)
	Heartbeat(context.Context, protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error)
	Pull(context.Context, protocol.PullRequest) (protocol.PullResponse, error)
	StartTask(context.Context, protocol.StartRequest) error
	Renew(context.Context, protocol.RenewRequest) (protocol.RenewResponse, error)
	UploadLogs(context.Context, protocol.LogsRequest) error
	Complete(context.Context, protocol.CompleteRequest) error
	AckCommand(context.Context, protocol.CommandAckRequest) error
}

type commandSource interface {
	Commands() <-chan protocol.Command
}

type configurationAPI interface {
	GetConfiguration(context.Context, protocol.ConfigGetRequest) (protocol.ConfigGetResponse, error)
}

type diagnosticAPI interface {
	ReportDiagnostic(context.Context, protocol.DiagnosticReport) error
}

type transportStatsAPI interface {
	TransportStats() protocol.TransportStats
}

type Options struct {
	AgentID            string
	Environment        string
	Version            string
	Labels             map[string]string
	Slots              int
	Capabilities       []string
	HeartbeatInterval  time.Duration
	LeaseRenewInterval time.Duration
	LongPollTimeout    time.Duration
	ShutdownTimeout    time.Duration
	LogChunkBytes      int
	SpoolDir           string
	CompletionDir      string
	SpoolMaxBytes      int64
	CompletionMaxBytes int64
	DeadLetterMaxBytes int64
	API                API
	Registry           *executor.Registry
	Logger             *slog.Logger
}

type Manager struct {
	options                             Options
	spool                               *spool.Store
	completionOutbox                    *completion.Outbox
	logger                              *slog.Logger
	mu                                  sync.Mutex
	running                             map[string]*runningAttempt
	draining                            bool
	workers                             sync.WaitGroup
	observedDropped                     atomic.Uint64
	observedSpoolDeadLetterEvicted      atomic.Uint64
	observedCompletionDeadLetterEvicted atomic.Uint64
	completionBackpressureLogged        atomic.Bool
	commandAcks                         chan protocol.CommandAckRequest
	configurationRevision               atomic.Int64
	configurationSettings               atomic.Value
	diagnosticIntervalNanos             atomic.Int64
	diagnosticMu                        sync.Mutex
	lastDiagnosticAt                    time.Time
	lastProcessCPUTime                  time.Duration
}

type runningAttempt struct {
	spec         protocol.TaskSpec
	startedAt    time.Time
	cancel       context.CancelFunc
	leaseExpires time.Time
	active       bool
	lastLogSeq   atomic.Uint64
}

func NewManager(options Options) (*Manager, error) {
	if err := protocol.ValidateAgentID(options.AgentID); err != nil {
		return nil, err
	}
	if options.Environment == "" || options.Slots <= 0 || options.Slots > protocol.MaxAgentSlots {
		return nil, errors.New("runtime environment and slots between 1 and 1000 are required")
	}
	if err := protocol.ValidateRegistrationMetadata(options.Labels, options.Capabilities); err != nil {
		return nil, err
	}
	if options.API == nil || options.Registry == nil {
		return nil, errors.New("agent API and handler registry are required")
	}
	if options.HeartbeatInterval <= 0 || options.LeaseRenewInterval <= 0 || options.LongPollTimeout <= 0 || options.ShutdownTimeout <= 0 {
		return nil, errors.New("agent timing values must be positive")
	}
	if options.LogChunkBytes < utf8.UTFMax || options.LogChunkBytes > protocol.MaxLogChunkBytes || options.CompletionMaxBytes <= 0 || options.DeadLetterMaxBytes <= 0 {
		return nil, errors.New("log chunk size must be 4..65536 bytes and durable queue capacities must be positive")
	}
	store, err := spool.Open(options.SpoolDir, options.SpoolMaxBytes, options.DeadLetterMaxBytes)
	if err != nil {
		return nil, err
	}
	completionOutbox, err := completion.Open(options.CompletionDir, options.DeadLetterMaxBytes)
	if err != nil {
		return nil, err
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	manager := &Manager{
		options:          options,
		spool:            store,
		completionOutbox: completionOutbox,
		logger:           logger,
		running:          make(map[string]*runningAttempt),
		commandAcks:      make(chan protocol.CommandAckRequest, protocol.MaxControlCommands),
	}
	manager.diagnosticIntervalNanos.Store(int64(defaultDiagnosticInterval))
	manager.configurationSettings.Store(map[string]any{})
	manager.reportDurableQueueEvictions()
	return manager, nil
}

func (m *Manager) Run(ctx context.Context) error {
	transportCtx, stopTransport := context.WithCancel(context.Background())
	defer stopTransport()
	if starter, ok := m.options.API.(interface{ Start(context.Context) }); ok {
		starter.Start(transportCtx)
	}
	hostname, _ := os.Hostname()
	response, err := m.options.API.Register(ctx, protocol.RegisterRequest{
		AgentID:      m.options.AgentID,
		Environment:  m.options.Environment,
		Hostname:     hostname,
		Version:      m.options.Version,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Labels:       cloneLabels(m.options.Labels),
		Capabilities: append([]string(nil), m.options.Capabilities...),
		TotalSlots:   m.options.Slots,
	})
	if err != nil {
		return fmt.Errorf("register agent: %w", err)
	}
	if !response.Accepted {
		return fmt.Errorf("agent registration rejected: %s", response.Message)
	}
	heartbeatInterval, leaseRenewInterval, err := registrationIntervals(
		m.options.HeartbeatInterval,
		m.options.LeaseRenewInterval,
		response,
	)
	if err != nil {
		return fmt.Errorf("invalid agent registration timing: %w", err)
	}
	if err = validateRegistrationLogChunkSize(m.options.LogChunkBytes, response); err != nil {
		return fmt.Errorf("invalid agent registration log limit: %w", err)
	}
	m.options.HeartbeatInterval = heartbeatInterval
	m.options.LeaseRenewInterval = leaseRenewInterval
	if err = m.syncConfiguration(ctx); err != nil {
		m.logger.Warn("initial Agent configuration synchronization failed", "error", err)
	}

	lifecycleCtx, stopLifecycle := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	loops.Add(8)
	go func() { defer loops.Done(); m.heartbeatLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.renewLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.logUploadLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.completionReplayLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.commandLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.commandAckLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.configurationLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.diagnosticLoop(lifecycleCtx) }()

	pullErr := m.pullLoop(ctx, lifecycleCtx)
	m.setDraining(true)
	m.sendHeartbeat(context.Background())
	m.waitForWorkers()
	stopLifecycle()
	loops.Wait()
	flushCtx, cancelFlush := context.WithTimeout(context.Background(), minDuration(10*time.Second, m.options.ShutdownTimeout))
	m.replayCompletions(flushCtx)
	m.flushLogs(flushCtx)
	cancelFlush()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return pullErr
}

func (m *Manager) pullLoop(parent, lifecycle context.Context) error {
	backoff := 100 * time.Millisecond
	for {
		if err := parent.Err(); err != nil {
			return err
		}
		if m.isDraining() {
			select {
			case <-parent.Done():
				return parent.Err()
			case <-time.After(25 * time.Millisecond):
				continue
			}
		}
		available := m.availableSlots()
		if available <= 0 {
			select {
			case <-parent.Done():
				return parent.Err()
			case <-time.After(10 * time.Millisecond):
				continue
			}
		}
		requestCtx, cancel := context.WithTimeout(parent, m.options.LongPollTimeout+5*time.Second)
		response, err := m.options.API.Pull(requestCtx, protocol.PullRequest{
			AgentID:        m.options.AgentID,
			Environment:    m.options.Environment,
			AvailableSlots: available,
			WaitSeconds:    max(1, int(m.options.LongPollTimeout/time.Second)),
			Capabilities:   append([]string(nil), m.options.Capabilities...),
		})
		cancel()
		if err != nil {
			m.logger.Warn("agent poll failed", "error", err)
			select {
			case <-parent.Done():
				return parent.Err()
			case <-time.After(backoff):
			}
			if backoff < 5*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = 100 * time.Millisecond
		for _, task := range response.Assignments {
			m.startTask(lifecycle, task)
		}
		if len(response.Assignments) == 0 {
			select {
			case <-parent.Done():
				return parent.Err()
			case <-time.After(minDuration(25*time.Millisecond, m.options.LongPollTimeout)):
			}
		}
	}
}

func (m *Manager) startTask(lifecycle context.Context, spec protocol.TaskSpec) {
	if spec.AttemptID == "" || spec.ExecutionID == "" || spec.LeaseToken == "" || spec.HandlerName == "" || spec.LeaseExpiresAt.IsZero() {
		m.logger.Warn("discard invalid assignment", "attemptId", spec.AttemptID)
		return
	}
	handler, ok := m.options.Registry.Get(spec.HandlerName)
	if !ok {
		handler = unsupportedHandler{name: spec.HandlerName}
	}
	taskCtx, cancel := taskContext(lifecycle, spec)
	running := &runningAttempt{spec: spec, startedAt: time.Now(), cancel: cancel, leaseExpires: spec.LeaseExpiresAt}
	m.mu.Lock()
	if m.draining || len(m.running) >= m.options.Slots {
		m.mu.Unlock()
		cancel()
		return
	}
	if _, exists := m.running[spec.AttemptID]; exists {
		m.mu.Unlock()
		cancel()
		return
	}
	m.running[spec.AttemptID] = running
	m.mu.Unlock()

	startCtx, startCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := m.options.API.StartTask(startCtx, protocol.StartRequest{
		AgentID:     m.options.AgentID,
		ExecutionID: spec.ExecutionID,
		JobID:       spec.JobID,
		ShardID:     spec.ShardID,
		AttemptID:   spec.AttemptID,
		LeaseToken:  spec.LeaseToken,
		StartedAt:   running.startedAt,
	})
	startCancel()
	if err != nil {
		m.removeRunning(spec.AttemptID)
		cancel()
		m.logger.Warn("task start acknowledgement failed", "attemptId", spec.AttemptID, "error", err)
		return
	}
	m.mu.Lock()
	if current := m.running[spec.AttemptID]; current == running {
		current.active = true
	}
	m.mu.Unlock()
	m.workers.Add(1)
	go func() {
		defer m.workers.Done()
		defer cancel()
		result := handler.Run(taskCtx, spec, &attemptLogger{manager: m, running: running})
		status := protocol.StatusSucceeded
		if errors.Is(taskCtx.Err(), context.DeadlineExceeded) {
			status = protocol.StatusTimedOut
			result.Retryable = true
		} else if errors.Is(taskCtx.Err(), context.Canceled) {
			status = protocol.StatusCancelled
			result.Retryable = true
		} else if result.Error != "" {
			status = protocol.StatusFailed
		}
		m.completeWithRetry(lifecycle, protocol.CompleteRequest{
			AgentID:         m.options.AgentID,
			ExecutionID:     spec.ExecutionID,
			JobID:           spec.JobID,
			ShardID:         spec.ShardID,
			AttemptID:       spec.AttemptID,
			LeaseToken:      spec.LeaseToken,
			Status:          status,
			ExitCode:        result.ExitCode,
			Output:          result.Output,
			OutputTruncated: result.OutputTruncated,
			Error:           result.Error,
			Retryable:       result.Retryable,
			FinishedAt:      time.Now(),
		})
		m.removeRunning(spec.AttemptID)
	}()
}

func normalizeCompletion(request protocol.CompleteRequest) protocol.CompleteRequest {
	request.Output = normalizeProtocolText(request.Output)
	request.Error = normalizeProtocolText(request.Error)
	request.Output, request.OutputTruncated = truncateCompletionField(
		request.Output, protocol.MaxCompletionOutputBytes, request.OutputTruncated,
	)
	request.Error, _ = truncateCompletionField(request.Error, protocol.MaxCompletionErrorBytes, false)
	raw, err := json.Marshal([]string{request.Output, request.Error})
	if err == nil && len(raw) <= protocol.MaxCompletionJSONBytes {
		return request
	}
	original := request.Output
	low, high := 0, len(original)
	for low < high {
		middle := low + (high-low+1)/2
		end := validUTF8PrefixEnd(original, middle)
		candidate, marshalErr := json.Marshal([]string{original[:end], request.Error})
		if marshalErr == nil && len(candidate) <= protocol.MaxCompletionJSONBytes {
			low = middle
		} else {
			high = middle - 1
		}
	}
	request.Output = original[:validUTF8PrefixEnd(original, low)]
	request.OutputTruncated = true
	return request
}

func truncateCompletionField(value string, limit int, alreadyTruncated bool) (string, bool) {
	if len(value) <= limit {
		return value, alreadyTruncated
	}
	return value[:validUTF8PrefixEnd(value, limit)], true
}

func validUTF8PrefixEnd(value string, limit int) int {
	end := min(len(value), limit)
	for end > 0 && !utf8.ValidString(value[:end]) {
		end--
	}
	return end
}

// normalizeProtocolText keeps durable log and completion records compatible
// with PostgreSQL TEXT/JSONB. Go strings may contain invalid UTF-8 and U+0000,
// while PostgreSQL's UTF-8 text types reject the latter entirely.
func normalizeProtocolText(value string) string {
	if value == "" {
		return ""
	}
	value = strings.ToValidUTF8(value, "�")
	return strings.ReplaceAll(value, "\x00", `\0`)
}

func (m *Manager) commandLoop(ctx context.Context) {
	source, ok := m.options.API.(commandSource)
	if !ok {
		<-ctx.Done()
		return
	}
	commands := source.Commands()
	for {
		select {
		case <-ctx.Done():
			return
		case command, open := <-commands:
			if !open {
				return
			}
			ack := m.prepareCommandAck(command)
			select {
			case m.commandAcks <- ack:
			default:
				// The local command has already been applied. The Server keeps the
				// command durable and will resend it, so dropping only this ACK is
				// safer than blocking command consumption behind a slow control RPC.
				m.logger.Warn("command acknowledgement queue is full", "commandId", command.ID)
			}
		}
	}
}

func (m *Manager) commandAckLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-m.commandAcks:
			m.sendCommandAck(ctx, request)
		}
	}
}

func (m *Manager) completeWithRetry(lifecycle context.Context, request protocol.CompleteRequest) {
	request = normalizeCompletion(request)
	backoff := 100 * time.Millisecond
	var entryID string
	for entryID == "" {
		var err error
		entryID, err = m.completionOutbox.Enqueue(request)
		if err == nil {
			break
		}
		m.logger.Error("persist task completion failed", "attemptId", request.AttemptID, "error", err)
		if !waitForRetry(lifecycle, backoff) {
			return
		}
		backoff = nextRetryBackoff(backoff)
	}
	ctx, cancel := context.WithTimeout(lifecycle, 10*time.Second)
	err := m.options.API.Complete(ctx, request)
	cancel()
	if err == nil {
		if ackErr := m.completionOutbox.Ack(entryID); ackErr != nil {
			m.logger.Error("acknowledge task completion failed", "attemptId", request.AttemptID, "error", ackErr)
		}
		return
	}
	m.logger.Warn("task completion callback deferred", "attemptId", request.AttemptID, "error", err)
	if failErr := m.completionOutbox.Fail(entryID, isPermanentDeliveryError(err), time.Now()); failErr != nil {
		m.logger.Error("record task completion delivery failure", "attemptId", request.AttemptID, "error", failErr)
	}
	m.reportDurableQueueEvictions()
}

func (m *Manager) completionReplayLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		m.replayCompletions(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Manager) replayCompletions(ctx context.Context) {
	entries, err := m.completionOutbox.Batch(32, time.Now())
	if err != nil {
		m.logger.Error("read task completion outbox failed", "error", err)
		return
	}
	for _, entry := range entries {
		request := normalizeCompletion(entry.Request)
		requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = m.options.API.Complete(requestCtx, request)
		cancel()
		if err != nil {
			m.logger.Warn("replayed task completion deferred", "attemptId", entry.Request.AttemptID, "error", err)
			if failErr := m.completionOutbox.Fail(entry.ID, isPermanentDeliveryError(err), time.Now()); failErr != nil {
				m.logger.Error("record replayed completion delivery failure", "attemptId", entry.Request.AttemptID, "error", failErr)
			}
			m.reportDurableQueueEvictions()
			continue
		}
		if err = m.completionOutbox.Ack(entry.ID); err != nil {
			m.logger.Error("acknowledge replayed task completion failed", "attemptId", entry.Request.AttemptID, "error", err)
			return
		}
	}
}

func isPermanentDeliveryError(err error) bool {
	var classified interface{ Permanent() bool }
	return errors.As(err, &classified) && classified.Permanent()
}

func (m *Manager) configurationLoop(ctx context.Context) {
	ticker := time.NewTicker(configurationPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			requestCtx, cancel := context.WithTimeout(ctx, minDuration(10*time.Second, configurationPollInterval))
			err := m.syncConfiguration(requestCtx)
			cancel()
			if err != nil {
				m.logger.Warn("Agent configuration synchronization failed", "error", err)
			}
		}
	}
}

func (m *Manager) syncConfiguration(ctx context.Context) error {
	api, ok := m.options.API.(configurationAPI)
	if !ok {
		return nil
	}
	knownRevision := m.configurationRevision.Load()
	response, err := api.GetConfiguration(ctx, protocol.ConfigGetRequest{KnownRevision: knownRevision})
	if err != nil {
		return err
	}
	if response.Revision <= 0 || response.Revision < knownRevision {
		return errors.New("server returned an invalid Agent configuration revision")
	}
	if !response.Changed {
		if response.Revision != knownRevision {
			return errors.New("unchanged Agent configuration revision does not match the local revision")
		}
		return nil
	}
	settings, err := cloneRemoteSettings(response.Settings)
	if err != nil {
		return err
	}
	interval := m.currentDiagnosticInterval()
	if value, exists := settings["diagnosticIntervalSeconds"]; exists {
		seconds, valid := configurationInteger(value)
		if !valid || seconds < 5 || seconds > 3600 {
			return errors.New("remote diagnostic interval must be between 5 and 3600 seconds")
		}
		interval = time.Duration(seconds) * time.Second
	}
	m.diagnosticIntervalNanos.Store(int64(interval))
	m.configurationSettings.Store(settings)
	m.configurationRevision.Store(response.Revision)
	return nil
}

func (m *Manager) RemoteSettings() map[string]any {
	settings, _ := m.configurationSettings.Load().(map[string]any)
	cloned, err := cloneRemoteSettings(settings)
	if err != nil {
		return map[string]any{}
	}
	return cloned
}

func cloneRemoteSettings(settings map[string]any) (map[string]any, error) {
	if settings == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, errors.New("remote Agent settings are not valid JSON")
	}
	cloned := make(map[string]any)
	if err = json.Unmarshal(raw, &cloned); err != nil {
		return nil, errors.New("remote Agent settings are not valid JSON")
	}
	return cloned, nil
}

func configurationInteger(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		if typed >= math.MinInt64 && typed <= math.MaxInt64 && typed == math.Trunc(typed) {
			return int64(typed), true
		}
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	}
	return 0, false
}

func (m *Manager) currentDiagnosticInterval() time.Duration {
	interval := time.Duration(m.diagnosticIntervalNanos.Load())
	if interval <= 0 {
		return defaultDiagnosticInterval
	}
	return interval
}

func (m *Manager) diagnosticLoop(ctx context.Context) {
	for {
		requestCtx, cancel := context.WithTimeout(ctx, minDuration(10*time.Second, m.currentDiagnosticInterval()))
		err := m.sendDiagnostic(requestCtx)
		cancel()
		if err != nil {
			m.logger.Warn("Agent diagnostic report failed", "error", err)
		}
		timer := time.NewTimer(m.currentDiagnosticInterval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (m *Manager) sendDiagnostic(ctx context.Context) error {
	api, ok := m.options.API.(diagnosticAPI)
	if !ok {
		return nil
	}
	report, err := m.collectDiagnosticReport()
	if err != nil {
		return err
	}
	return api.ReportDiagnostic(ctx, report)
}

func (m *Manager) collectDiagnosticReport() (protocol.DiagnosticReport, error) {
	now := time.Now().UTC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	diskFree, err := diskFreeBytes(filepath.Dir(filepath.Clean(m.options.SpoolDir)))
	if err != nil {
		return protocol.DiagnosticReport{}, err
	}
	spoolStats, err := m.spool.Stats()
	if err != nil {
		return protocol.DiagnosticReport{}, err
	}
	outboxStats, err := m.completionOutbox.Stats()
	if err != nil {
		return protocol.DiagnosticReport{}, err
	}
	transportStats := protocol.TransportStats{}
	if source, ok := m.options.API.(transportStatsAPI); ok {
		transportStats = source.TransportStats()
	}
	runningTasks := len(m.runningSnapshot())
	return protocol.DiagnosticReport{
		CollectedAt: now.Format(time.RFC3339Nano), CpuPercent: m.sampleCPUPercent(now),
		MemoryBytes: int64(memory.Sys), HeapBytes: int64(memory.HeapAlloc), DiskFreeBytes: diskFree,
		Goroutines: runtime.NumGoroutine(), GcPauseNs: int64(memory.PauseTotalNs), OpenFds: openFDCount(),
		RunningTasks: runningTasks, QueueDepth: 0, SpoolBytes: spoolStats.ActiveBytes,
		OutboxItems: outboxStats.Pending, DeadLetterItems: spoolStats.DeadLetterItems + outboxStats.DeadLetter,
		ReconnectCount: transportStats.ReconnectCount, WebsocketRttMs: transportStats.WebsocketRTTMs,
		HandlerMetrics: map[string]any{
			"availableSlots": m.availableSlots(), "draining": m.isDraining(),
			"spoolItems": spoolStats.ActiveItems, "completionPendingBytes": outboxStats.PendingBytes,
			"droppedLogs": m.spool.Dropped(),
		},
	}, nil
}

func (m *Manager) sampleCPUPercent(now time.Time) float64 {
	cpuTime := processCPUTime()
	m.diagnosticMu.Lock()
	defer m.diagnosticMu.Unlock()
	previousAt, previousCPU := m.lastDiagnosticAt, m.lastProcessCPUTime
	m.lastDiagnosticAt, m.lastProcessCPUTime = now, cpuTime
	if previousAt.IsZero() || cpuTime < previousCPU || !now.After(previousAt) {
		return 0
	}
	percent := float64(cpuTime-previousCPU) / float64(now.Sub(previousAt)) * 100 / float64(max(1, runtime.NumCPU()))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func (m *Manager) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(m.options.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.sendHeartbeat(ctx)
		}
	}
}

func (m *Manager) sendHeartbeat(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, minDuration(10*time.Second, m.options.HeartbeatInterval))
	defer cancel()
	_, err := m.options.API.Heartbeat(ctx, protocol.HeartbeatRequest{
		AgentID:        m.options.AgentID,
		Environment:    m.options.Environment,
		Draining:       m.isDraining(),
		TotalSlots:     m.options.Slots,
		AvailableSlots: m.availableSlots(),
		Running:        m.runningSnapshot(),
	})
	if err != nil {
		m.logger.Warn("agent heartbeat failed", "error", err)
		return
	}
}

func (m *Manager) prepareCommandAck(command protocol.Command) protocol.CommandAckRequest {
	status := protocol.CommandStatusFailed
	message := "command not applicable"
	switch command.Type {
	case protocol.CommandDrain:
		m.setDraining(true)
		status, message = protocol.CommandStatusCompleted, "agent draining"
	case protocol.CommandResume:
		m.setDraining(false)
		status, message = protocol.CommandStatusCompleted, "agent resumed"
	case protocol.CommandCancel:
		m.mu.Lock()
		running := m.running[command.AttemptID]
		m.mu.Unlock()
		if running != nil {
			running.cancel()
			status, message = protocol.CommandStatusAccepted, "attempt cancellation requested"
		}
	default:
		message = "unknown command"
	}
	return protocol.CommandAckRequest{
		AgentID: m.options.AgentID, CommandID: command.ID, Status: status, Message: message,
	}
}

func (m *Manager) sendCommandAck(parent context.Context, request protocol.CommandAckRequest) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	if err := m.options.API.AckCommand(ctx, request); err != nil {
		m.logger.Warn("command acknowledgement failed", "commandId", request.CommandID, "error", err)
	}
}

func (m *Manager) renewLoop(ctx context.Context) {
	ticker := time.NewTicker(m.options.LeaseRenewInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.renew(ctx)
		}
	}
}

func (m *Manager) renew(ctx context.Context) {
	m.mu.Lock()
	items := make([]protocol.LeaseRef, 0, len(m.running))
	for _, running := range m.running {
		if !running.active {
			continue
		}
		items = append(items, protocol.LeaseRef{AttemptID: running.spec.AttemptID, LeaseToken: running.spec.LeaseToken})
	}
	m.mu.Unlock()
	if len(items) == 0 {
		return
	}
	requestCtx, cancel := context.WithTimeout(ctx, minDuration(10*time.Second, m.options.LeaseRenewInterval))
	response, err := m.options.API.Renew(requestCtx, protocol.RenewRequest{AgentID: m.options.AgentID, Items: items})
	cancel()
	if err != nil {
		m.cancelExpiredLeases(time.Now())
		m.logger.Warn("lease renewal failed", "error", err)
		return
	}
	m.mu.Lock()
	for _, result := range response.Items {
		running := m.running[result.AttemptID]
		if running == nil {
			continue
		}
		if !result.Accepted {
			running.cancel()
			continue
		}
		if result.LeaseExpiresAt == nil || result.LeaseExpiresAt.IsZero() {
			running.cancel()
			continue
		}
		running.leaseExpires = *result.LeaseExpiresAt
	}
	m.mu.Unlock()
	m.cancelExpiredLeases(time.Now())
}

func (m *Manager) cancelExpiredLeases(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, running := range m.running {
		if !running.leaseExpires.IsZero() && !running.leaseExpires.After(now) {
			running.cancel()
		}
	}
}

func (m *Manager) logUploadLoop(ctx context.Context) {
	interval := minDuration(time.Second, m.options.HeartbeatInterval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.flushLogs(ctx)
		}
	}
}

func (m *Manager) flushLogs(parent context.Context) {
	for batch := 0; batch < 8; batch++ {
		entries, err := m.spool.Batch(64)
		m.reportDroppedLogs()
		m.reportDurableQueueEvictions()
		if err != nil {
			m.logger.Warn("read local log spool failed", "error", err)
			return
		}
		if len(entries) == 0 {
			return
		}
		if !m.uploadLogEntries(parent, entries) {
			return
		}
	}
}

// uploadLogEntries recursively isolates a permanently invalid chunk so one
// stale attempt cannot dead-letter otherwise valid logs in the same batch.
func (m *Manager) uploadLogEntries(parent context.Context, entries []spool.Entry) bool {
	if len(entries) == 0 {
		return true
	}
	chunks := make([]protocol.LogChunk, 0, len(entries))
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		chunks = append(chunks, entry.Chunk)
		ids = append(ids, entry.ID)
	}
	request := protocol.LogsRequest{AgentID: m.options.AgentID, Chunks: chunks}
	encoded, err := json.Marshal(request)
	if err != nil {
		m.logger.Warn("encode local log upload failed", "error", err)
		return false
	}
	if len(encoded) > maxLogUploadPayloadBytes {
		if len(entries) > 1 {
			middle := len(entries) / 2
			return m.uploadLogEntries(parent, entries[:middle]) && m.uploadLogEntries(parent, entries[middle:])
		}
		if deadLetterErr := m.spool.DeadLetter(ids); deadLetterErr != nil {
			m.logger.Warn("dead-letter oversized local log entry failed", "error", deadLetterErr)
			return false
		}
		m.logger.Warn("oversized local log entry moved to dead-letter", "attemptId", entries[0].Chunk.AttemptID, "seq", entries[0].Chunk.Seq)
		return true
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	err = m.options.API.UploadLogs(ctx, request)
	cancel()
	if err == nil {
		if err = m.spool.Ack(ids); err != nil {
			m.logger.Warn("acknowledge local log spool failed", "error", err)
			return false
		}
		return true
	}
	if !isPermanentDeliveryError(err) {
		m.logger.Warn("log upload failed; batch retained for retry", "error", err)
		return false
	}
	if len(entries) > 1 {
		middle := len(entries) / 2
		return m.uploadLogEntries(parent, entries[:middle]) && m.uploadLogEntries(parent, entries[middle:])
	}
	if deadLetterErr := m.spool.DeadLetter(ids); deadLetterErr != nil {
		m.logger.Warn("dead-letter permanently rejected log entry failed", "error", deadLetterErr)
		return false
	}
	m.logger.Warn("log entry permanently rejected and moved to dead-letter", "attemptId", entries[0].Chunk.AttemptID, "seq", entries[0].Chunk.Seq, "error", err)
	m.reportDroppedLogs()
	m.reportDurableQueueEvictions()
	return true
}

func (m *Manager) reportDroppedLogs() {
	dropped := m.spool.Dropped()
	for {
		previous := m.observedDropped.Load()
		if dropped <= previous {
			return
		}
		if m.observedDropped.CompareAndSwap(previous, dropped) {
			m.logger.Warn("log spool dropped entries", "count", dropped-previous, "total", dropped)
			return
		}
	}
}

func (m *Manager) reportDurableQueueEvictions() {
	reportCounterIncrease(m.logger, "log dead-letter artifacts evicted by capacity limit", &m.observedSpoolDeadLetterEvicted, m.spool.DeadLetterEvicted())
	stats, err := m.completionOutbox.Stats()
	if err != nil {
		m.logger.Warn("read completion outbox statistics failed", "error", err)
		return
	}
	reportCounterIncrease(m.logger, "completion dead-letter artifacts evicted by capacity limit", &m.observedCompletionDeadLetterEvicted, stats.DeadLetterEvicted)
}

func reportCounterIncrease(logger *slog.Logger, message string, observed *atomic.Uint64, current uint64) {
	for {
		previous := observed.Load()
		if current <= previous {
			return
		}
		if observed.CompareAndSwap(previous, current) {
			logger.Warn(message, "count", current-previous, "total", current)
			return
		}
	}
}

func (m *Manager) waitForWorkers() {
	done := make(chan struct{})
	go func() { m.workers.Wait(); close(done) }()
	timer := time.NewTimer(m.options.ShutdownTimeout)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-timer.C:
		m.cancelAll()
	}
	finalTimer := time.NewTimer(minDuration(5*time.Second, m.options.ShutdownTimeout))
	defer finalTimer.Stop()
	select {
	case <-done:
	case <-finalTimer.C:
		m.logger.Error("tasks did not stop before shutdown deadline")
	}
}

func (m *Manager) cancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, running := range m.running {
		running.cancel()
	}
}

func (m *Manager) removeRunning(attemptID string) {
	m.mu.Lock()
	delete(m.running, attemptID)
	m.mu.Unlock()
}

func (m *Manager) setDraining(value bool) {
	m.mu.Lock()
	m.draining = value
	m.mu.Unlock()
}

func (m *Manager) isDraining() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.draining
}

func (m *Manager) availableSlots() int {
	pendingBytes := m.completionOutbox.PendingBytes()
	if pendingBytes >= m.options.CompletionMaxBytes {
		if m.completionBackpressureLogged.CompareAndSwap(false, true) {
			m.logger.Warn("completion outbox backpressure active", "pendingBytes", pendingBytes, "thresholdBytes", m.options.CompletionMaxBytes)
		}
		return 0
	}
	if m.completionBackpressureLogged.CompareAndSwap(true, false) {
		m.logger.Info("completion outbox backpressure cleared", "pendingBytes", pendingBytes)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	available := m.options.Slots - len(m.running)
	if available < 0 {
		return 0
	}
	return available
}

func (m *Manager) runningSnapshot() []protocol.RunningAttempt {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]protocol.RunningAttempt, 0, len(m.running))
	for _, running := range m.running {
		if !running.active {
			continue
		}
		items = append(items, protocol.RunningAttempt{
			ExecutionID: running.spec.ExecutionID, JobID: running.spec.JobID, ShardID: running.spec.ShardID, AttemptID: running.spec.AttemptID,
			LeaseToken: running.spec.LeaseToken,
			StartedAt:  running.startedAt, LastLogSeq: running.lastLogSeq.Load(), HandlerName: running.spec.HandlerName,
		})
	}
	return items
}

type attemptLogger struct {
	manager *Manager
	running *runningAttempt
}

func (l *attemptLogger) Write(stream string, data []byte) error {
	content := normalizeProtocolText(string(data))
	for len(content) > 0 {
		size := min(len(content), l.manager.options.LogChunkBytes)
		// Avoid cutting a valid UTF-8 rune at the chunk boundary. The Server
		// limit is byte-based, so move only the incomplete suffix to the next
		// chunk rather than allowing JSON to replace it during marshal.
		size = validUTF8PrefixEnd(content, size)
		chunk := content[:size]
		content = content[size:]
		seq := l.running.lastLogSeq.Add(1)
		_, err := l.manager.spool.Enqueue(protocol.LogChunk{
			ExecutionID: l.running.spec.ExecutionID, JobID: l.running.spec.JobID, ShardID: l.running.spec.ShardID, AttemptID: l.running.spec.AttemptID,
			LeaseToken: l.running.spec.LeaseToken,
			Seq:        seq, Stream: stream, Content: chunk, CreatedAt: time.Now(),
		})
		if err != nil {
			l.manager.logger.Warn("write local log spool failed", "attemptId", l.running.spec.AttemptID, "error", err)
		}
		l.manager.reportDroppedLogs()
	}
	return nil
}

type unsupportedHandler struct{ name string }

func (h unsupportedHandler) Run(context.Context, protocol.TaskSpec, executor.Logger) executor.Result {
	return executor.Result{ExitCode: -1, Error: fmt.Sprintf("unsupported handler %q", h.name), Retryable: false}
}

func taskContext(parent context.Context, spec protocol.TaskSpec) (context.Context, context.CancelFunc) {
	deadline := time.Time{}
	if spec.TimeoutSeconds > 0 {
		deadline = time.Now().Add(time.Duration(spec.TimeoutSeconds) * time.Second)
	}
	if spec.DeadlineAt != nil && (deadline.IsZero() || spec.DeadlineAt.Before(deadline)) {
		deadline = *spec.DeadlineAt
	}
	if !deadline.IsZero() {
		return context.WithDeadline(parent, deadline)
	}
	return context.WithCancel(parent)
}

func cloneLabels(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func minDuration(left, right time.Duration) time.Duration {
	if left < right {
		return left
	}
	return right
}

func registrationIntervals(localHeartbeat, localRenew time.Duration, response protocol.RegisterResponse) (time.Duration, time.Duration, error) {
	const maxServerIntervalSeconds = int((24 * time.Hour) / time.Second)
	if response.HeartbeatIntervalSeconds <= 0 || response.HeartbeatIntervalSeconds > maxServerIntervalSeconds {
		return 0, 0, errors.New("heartbeat interval must be between 1 second and 24 hours")
	}
	if response.LeaseTTLSeconds <= 1 || response.LeaseTTLSeconds > maxServerIntervalSeconds {
		return 0, 0, errors.New("lease TTL must be between 2 seconds and 24 hours")
	}
	serverHeartbeat := time.Duration(response.HeartbeatIntervalSeconds) * time.Second
	serverLeaseTTL := time.Duration(response.LeaseTTLSeconds) * time.Second
	safeRenew := serverLeaseTTL / 3
	if safeRenew < time.Second {
		safeRenew = time.Second
	}
	return minDuration(localHeartbeat, serverHeartbeat), minDuration(localRenew, safeRenew), nil
}

func validateRegistrationLogChunkSize(localBytes int, response protocol.RegisterResponse) error {
	if response.MaxLogChunkBytes < utf8.UTFMax || response.MaxLogChunkBytes > protocol.MaxLogChunkBytes {
		return errors.New("server log chunk limit must be between 4 and 65536 bytes")
	}
	if localBytes < utf8.UTFMax || localBytes > response.MaxLogChunkBytes {
		return errors.New("agent log chunk size exceeds the server limit")
	}
	return nil
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextRetryBackoff(current time.Duration) time.Duration {
	if current >= 5*time.Second {
		return 5 * time.Second
	}
	return minDuration(current*2, 5*time.Second)
}
