package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	agentlogging "vogo-agent-client/logging"
	wsprotocol "vogo-agent-client/protocol"
	"vogo-task-agent/internal/completion"
	"vogo-task-agent/internal/executor"
	"vogo-task-agent/internal/profiling"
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
	Logger             agentlogging.Logger
}

type Manager struct {
	options Options
	// leaseTTL is the Server's lease duration from registration; while the
	// tenant is in maintenance local leases are held this far ahead.
	leaseTTL                            time.Duration
	spool                               *spool.Store
	completionOutbox                    *completion.Outbox
	logger                              agentlogging.Logger
	mu                                  sync.Mutex
	running                             map[string]*runningAttempt
	draining                            bool
	workers                             sync.WaitGroup
	observedDropped                     atomic.Uint64
	observedSpoolDeadLetterEvicted      atomic.Uint64
	observedCompletionDeadLetterEvicted atomic.Uint64
	completionBackpressureLogged        atomic.Bool
	commandAcks                         chan protocol.CommandAckRequest
	profiler                            *profiling.Worker
	slotLimit                           atomic.Int64
	configurationRequired               atomic.Bool
	configurationRevision               atomic.Int64
	configurationSettings               atomic.Value
	diagnosticIntervalNanos             atomic.Int64
	diagnosticMu                        sync.Mutex
	lastDiagnosticAt                    time.Time
	lastProcessCPUTime                  time.Duration
	handlerMetrics                      sync.Map
}

type handlerMetric struct {
	runs               atomic.Uint64
	succeeded          atomic.Uint64
	failed             atomic.Uint64
	totalDurationNanos atomic.Int64
	maxDurationNanos   atomic.Int64
}

// maintenanceRetryDelay is how often a report refused because the tenant is in
// maintenance (backup, restore) is retried. It does not back off like a failed
// delivery, so reports reach the Server within seconds after maintenance ends;
// the Server extends running attempts' leases by at least a minute when it
// leaves maintenance. Tests shorten it.
var maintenanceRetryDelay = 5 * time.Second

type runningAttempt struct {
	spec         protocol.TaskSpec
	startedAt    time.Time
	cancel       context.CancelFunc
	leaseExpires time.Time
	active       bool
	lastLogSeq   atomic.Uint64
	// logBytes is the attempt's spooled log budget usage, charged the same way
	// as the Server (content bytes plus a fixed per-chunk overhead).
	logBytes     atomic.Int64
	logTruncated atomic.Bool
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
		logger = agentlogging.Default()
	}
	manager := &Manager{
		options:          options,
		spool:            store,
		completionOutbox: completionOutbox,
		logger:           logger,
		running:          make(map[string]*runningAttempt),
		commandAcks:      make(chan protocol.CommandAckRequest, protocol.MaxControlCommands),
	}
	if api, ok := options.API.(profiling.API); ok {
		manager.profiler = profiling.NewWorker(options.AgentID, api, logger)
	}
	manager.diagnosticIntervalNanos.Store(int64(defaultDiagnosticInterval))
	manager.slotLimit.Store(int64(options.Slots))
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
	response, err := m.register(ctx, protocol.RegisterRequest{
		AgentID:      m.options.AgentID,
		Environment:  m.options.Environment,
		Hostname:     hostname,
		Version:      m.options.Version,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Labels:       cloneLabels(m.options.Labels),
		Capabilities: m.currentCapabilities(),
		Scripts:      m.options.Registry.Scripts(),
		TotalSlots:   m.currentSlotLimit(),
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
	m.leaseTTL = time.Duration(response.LeaseTTLSeconds) * time.Second
	if _, required := m.options.API.(configurationAPI); required {
		m.configurationRequired.Store(true)
	}
	if err = m.syncConfiguration(ctx); err != nil {
		m.logger.Warn("initial Agent configuration synchronization failed", "error", err)
	}

	lifecycleCtx, stopLifecycle := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	loops.Add(9)
	go func() { defer loops.Done(); m.heartbeatLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.renewLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.logUploadLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.completionReplayLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.commandLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.commandAckLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.configurationLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.diagnosticLoop(lifecycleCtx) }()
	go func() { defer loops.Done(); m.profileLoop(lifecycleCtx) }()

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

// register registers the Agent. While the tenant is in maintenance it retries
// every maintenanceRetryDelay instead of failing the process start.
func (m *Manager) register(ctx context.Context, request protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	for {
		response, err := m.options.API.Register(ctx, request)
		if !wsprotocol.IsTenantMaintenance(err) {
			return response, err
		}
		m.logger.Warn("tenant in maintenance; agent registration deferred", "error", err)
		if !waitForRetry(ctx, maintenanceRetryDelay) {
			return response, err
		}
	}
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
			Capabilities:   m.currentCapabilities(),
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
			m.startTask(parent, lifecycle, task)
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

func (m *Manager) startTask(parent, lifecycle context.Context, spec protocol.TaskSpec) {
	if spec.AttemptID == "" || spec.ExecutionID == "" || spec.LeaseToken == "" || spec.HandlerName == "" || spec.LeaseExpiresAt.IsZero() {
		m.logger.Warn("discard invalid assignment", "attemptId", spec.AttemptID)
		return
	}
	handler, ok := m.options.Registry.Get(spec.HandlerName)
	if !ok {
		handler = unsupportedHandler{name: spec.HandlerName}
	}
	attemptCtx, cancel := context.WithCancel(lifecycle)
	running := &runningAttempt{spec: spec, startedAt: time.Now(), cancel: cancel, leaseExpires: spec.LeaseExpiresAt}
	m.mu.Lock()
	if m.draining || len(m.running) >= m.currentSlotLimit() {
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

	deferred, err := m.acknowledgeStart(parent, attemptCtx, running)
	if err != nil {
		m.removeRunning(spec.AttemptID)
		cancel()
		m.logger.Warn("task start acknowledgement failed", "attemptId", spec.AttemptID, "error", err)
		return
	}
	if deferred {
		// The assignment's deadline counts from the claim; the Server counts
		// the timeout from the start acknowledgement it just accepted.
		spec.DeadlineAt = nil
	}
	taskCtx, cancelDeadline := taskContext(attemptCtx, spec)
	m.mu.Lock()
	if current := m.running[spec.AttemptID]; current == running {
		current.active = true
	}
	m.mu.Unlock()
	m.workers.Add(1)
	go func() {
		defer m.workers.Done()
		defer cancel()
		defer cancelDeadline()
		handlerStartedAt := time.Now()
		logger := &attemptLogger{manager: m, running: running}
		result := handler.Run(taskCtx, spec, logger)
		// The handler has returned, so the process output has been fully read:
		// spool what is still waiting in the coalescing window before completion.
		logger.Close()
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
		if result.Error != "" {
			m.logger.Warn(
				"task handler execution failed", "attemptId", spec.AttemptID,
				"handler", boundedLogValue(spec.HandlerName), "error", result.Error,
			)
		}
		m.recordHandlerResult(spec.HandlerName, status == protocol.StatusSucceeded, time.Since(handlerStartedAt))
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

// acknowledgeStart reports the start and returns once the Server accepts it;
// the task does not run before that. While the tenant is in maintenance it
// retries every maintenanceRetryDelay (deferred is true), keeping the slot,
// reporting the time of each retry as the start time (the task has not run
// yet) and holding the local lease. It gives up when the Agent stops or the
// attempt is cancelled; the Server then reclaims the expired lease.
func (m *Manager) acknowledgeStart(parent, attemptCtx context.Context, running *runningAttempt) (bool, error) {
	waitCtx, stop := context.WithCancel(attemptCtx)
	defer stop()
	stopAfterParent := context.AfterFunc(parent, stop)
	defer stopAfterParent()
	spec := running.spec
	for deferred := false; ; deferred = true {
		m.mu.Lock()
		startedAt := running.startedAt
		m.mu.Unlock()
		startCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := m.options.API.StartTask(startCtx, protocol.StartRequest{
			AgentID:     m.options.AgentID,
			ExecutionID: spec.ExecutionID,
			JobID:       spec.JobID,
			ShardID:     spec.ShardID,
			AttemptID:   spec.AttemptID,
			LeaseToken:  spec.LeaseToken,
			StartedAt:   startedAt,
		})
		cancel()
		if !wsprotocol.IsTenantMaintenance(err) {
			return deferred, err
		}
		m.logger.Warn("tenant in maintenance; task start deferred", "attemptId", spec.AttemptID)
		if !waitForRetry(waitCtx, maintenanceRetryDelay) {
			return true, err
		}
		now := time.Now()
		m.mu.Lock()
		running.startedAt = now
		m.holdLeaseLocked(running, now)
		m.mu.Unlock()
	}
}

// holdLeaseLocked keeps a lease from expiring locally while the tenant is in
// maintenance: the Server refuses renewals then and extends the leases when
// maintenance ends. Callers hold m.mu.
func (m *Manager) holdLeaseLocked(running *runningAttempt, now time.Time) {
	if held := now.Add(m.leaseTTL); running.leaseExpires.Before(held) {
		running.leaseExpires = held
	}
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
			if command.Type == protocol.CommandProfile && command.ValidationError == "" && m.submitProfile(command) {
				// The profiler acknowledges the command itself when its collection starts.
				continue
			}
			ack := m.prepareCommandAck(command)
			if ack.Status == protocol.CommandStatusFailed {
				m.logger.Warn("control command rejected", "commandId", boundedLogValue(command.ID), "commandType", boundedLogValue(command.Type))
			}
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

// submitProfile queues a profile command; false means it must be rejected.
func (m *Manager) submitProfile(command protocol.Command) bool {
	return m.profiler != nil && m.profiler.Submit(command)
}

func (m *Manager) profileLoop(ctx context.Context) {
	if m.profiler == nil {
		<-ctx.Done()
		return
	}
	m.profiler.Run(ctx)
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
	if failErr := m.deferCompletion(entryID, err); failErr != nil {
		m.logger.Error("record task completion delivery failure", "attemptId", request.AttemptID, "error", failErr)
	}
	m.reportDurableQueueEvictions()
}

// deferCompletion records a refused completion delivery. A refusal because
// the tenant is in maintenance is retried after maintenanceRetryDelay without
// counting as a failure; other errors back off, and permanent ones move to the
// dead-letter directory.
func (m *Manager) deferCompletion(entryID string, err error) error {
	if wsprotocol.IsTenantMaintenance(err) {
		return m.completionOutbox.Postpone(entryID, time.Now().Add(maintenanceRetryDelay))
	}
	return m.completionOutbox.Fail(entryID, isPermanentDeliveryError(err), time.Now())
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
		request := entry.Request
		requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = m.options.API.Complete(requestCtx, request)
		cancel()
		if err != nil {
			m.logger.Warn("replayed task completion deferred", "attemptId", entry.Request.AttemptID, "error", err)
			if failErr := m.deferCompletion(entry.ID, err); failErr != nil {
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
	if err = m.options.Registry.ValidateImmutableSettings(settings); err != nil {
		return err
	}
	if !configurationKeysAllowed(
		settings, "diagnosticIntervalSeconds", "maxConcurrency", "handlers", "http", "runtime",
	) {
		return errors.New("remote Task Agent configuration contains an unsupported top-level field")
	}
	interval := defaultDiagnosticInterval
	if value, exists := settings["diagnosticIntervalSeconds"]; exists {
		seconds, valid := configurationInteger(value)
		if !valid || seconds < 5 || seconds > 3600 {
			return errors.New("remote diagnostic interval must be between 5 and 3600 seconds")
		}
		interval = time.Duration(seconds) * time.Second
	}
	slotLimit := m.options.Slots
	if value, exists := settings["maxConcurrency"]; exists {
		limit, valid := configurationInteger(value)
		if !valid || limit < 1 {
			return errors.New("remote maxConcurrency must be a positive integer")
		}
		if limit > int64(m.options.Slots) {
			slotLimit = m.options.Slots
			m.logger.Warn(
				"remote maxConcurrency exceeds packaged Agent capacity; applying local cap",
				"revision", response.Revision, "requested", limit,
				"packagedSlots", m.options.Slots, "effective", slotLimit,
			)
		} else {
			slotLimit = int(limit)
		}
	}
	remoteExecutor, err := parseExecutorRemoteConfiguration(settings)
	if err != nil {
		return err
	}
	if m.options.Registry.SupportsRemoteConfiguration() {
		if err = m.options.Registry.Reconfigure(remoteExecutor); err != nil {
			return fmt.Errorf("apply remote Task Agent execution policy: %w", err)
		}
	}
	m.diagnosticIntervalNanos.Store(int64(interval))
	m.slotLimit.Store(int64(slotLimit))
	m.configurationSettings.Store(settings)
	m.configurationRevision.Store(response.Revision)
	return nil
}

func parseExecutorRemoteConfiguration(settings map[string]any) (executor.RemoteConfiguration, error) {
	remote := executor.RemoteConfiguration{}
	if value, exists := settings["handlers"]; exists {
		handlers, valid := configurationObject(value)
		if !valid || !configurationKeysAllowed(handlers, "enabled", "maxOutputBytes", "killGraceSeconds") {
			return remote, errors.New("remote handlers configuration contains an invalid or unsupported field")
		}
		if raw, ok := handlers["enabled"]; ok {
			items, valid := configurationStringSlice(raw)
			if !valid {
				return remote, errors.New("remote handlers.enabled must be a string array")
			}
			remote.Enabled = &items
		}
		if raw, ok := handlers["maxOutputBytes"]; ok {
			value, valid := configurationPositiveInt(raw)
			if !valid {
				return remote, errors.New("remote handlers.maxOutputBytes must be a positive integer")
			}
			remote.MaxOutputBytes = &value
		}
		if raw, ok := handlers["killGraceSeconds"]; ok {
			seconds, valid := configurationPositiveInt(raw)
			if !valid {
				return remote, errors.New("remote handlers.killGraceSeconds must be a positive integer")
			}
			duration := time.Duration(seconds) * time.Second
			remote.KillGrace = &duration
		}
	}
	if value, exists := settings["http"]; exists {
		httpSettings, valid := configurationObject(value)
		if !valid || !configurationKeysAllowed(httpSettings, "timeoutSeconds", "maxResponseBytes", "allowedCidrs") {
			return remote, errors.New("remote HTTP configuration contains an invalid or unsupported field")
		}
		remote.HTTP = &executor.RemoteHTTPConfiguration{}
		if raw, ok := httpSettings["timeoutSeconds"]; ok {
			seconds, valid := configurationPositiveInt(raw)
			if !valid {
				return remote, errors.New("remote http.timeoutSeconds must be a positive integer")
			}
			duration := time.Duration(seconds) * time.Second
			remote.HTTP.Timeout = &duration
		}
		if raw, ok := httpSettings["maxResponseBytes"]; ok {
			bytes, valid := configurationInteger(raw)
			if !valid || bytes <= 0 {
				return remote, errors.New("remote http.maxResponseBytes must be a positive integer")
			}
			remote.HTTP.MaxResponseBytes = &bytes
		}
		if raw, ok := httpSettings["allowedCidrs"]; ok {
			items, valid := configurationStringSlice(raw)
			if !valid {
				return remote, errors.New("remote http.allowedCidrs must be a string array")
			}
			remote.HTTP.AllowedCIDRs = &items
		}
	}
	if value, exists := settings["runtime"]; exists {
		runtimeSettings, valid := configurationObject(value)
		if !valid || !configurationKeysAllowed(runtimeSettings, "maxExecutionSeconds", "maxPayloadBytes") {
			return remote, errors.New("remote runtime configuration contains an invalid or unsupported field")
		}
		limits := executor.RuntimeLimits{}
		fields := []struct {
			name   string
			target *int
		}{
			{"maxExecutionSeconds", &limits.MaxExecutionSeconds},
			{"maxPayloadBytes", &limits.MaxPayloadBytes},
		}
		for _, field := range fields {
			if raw, ok := runtimeSettings[field.name]; ok {
				value, valid := configurationPositiveInt(raw)
				if !valid {
					return remote, fmt.Errorf("remote runtime.%s must be a positive integer", field.name)
				}
				*field.target = value
			}
		}
		remote.Runtime = &limits
	}
	return remote, nil
}

func configurationObject(value any) (map[string]any, bool) {
	result, ok := value.(map[string]any)
	return result, ok
}

func configurationStringSlice(value any) ([]string, bool) {
	switch items := value.(type) {
	case []string:
		result := append([]string(nil), items...)
		for _, item := range result {
			if strings.TrimSpace(item) == "" {
				return nil, false
			}
		}
		return result, true
	case []any:
		result := make([]string, 0, len(items))
		for _, item := range items {
			text, ok := item.(string)
			if !ok || strings.TrimSpace(text) == "" {
				return nil, false
			}
			result = append(result, text)
		}
		return result, true
	default:
		return nil, false
	}
}

func configurationKeysAllowed(values map[string]any, allowed ...string) bool {
	set := make(map[string]struct{}, len(allowed))
	for _, item := range allowed {
		set[item] = struct{}{}
	}
	for key := range values {
		if _, ok := set[key]; !ok {
			return false
		}
	}
	return true
}

func configurationPositiveInt(value any) (int, bool) {
	parsed, ok := configurationInteger(value)
	if !ok || parsed <= 0 || int64(int(parsed)) != parsed {
		return 0, false
	}
	return int(parsed), true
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
		m.logger.Warn("read Agent data disk metric failed", "error", err)
		diskFree = nil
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
	cpuPercent := m.sampleCPUPercent(now)
	memoryBytes := processRSSBytes()
	openFDs := openFDCount()
	unavailable := make([]string, 0, 5)
	for _, metric := range []struct {
		name      string
		available bool
	}{
		{"cpuPercent", cpuPercent != nil}, {"memoryBytes", memoryBytes != nil},
		{"diskFreeBytes", diskFree != nil}, {"openFds", openFDs != nil},
		{"websocketRttMs", transportStats.WebsocketRTTMs != nil},
	} {
		if !metric.available {
			unavailable = append(unavailable, metric.name)
		}
	}
	return protocol.DiagnosticReport{
		CollectedAt: now.Format(time.RFC3339Nano), CpuPercent: cpuPercent,
		MemoryBytes: memoryBytes, HeapBytes: int64(memory.HeapAlloc), DiskFreeBytes: diskFree,
		Goroutines: runtime.NumGoroutine(), GcPauseNs: int64(memory.PauseTotalNs), OpenFds: openFDs,
		RunningTasks: runningTasks, QueueDepth: transportStats.QueueDepth + len(m.commandAcks), SpoolBytes: spoolStats.ActiveBytes,
		OutboxItems: outboxStats.Pending, DeadLetterItems: spoolStats.DeadLetterItems + outboxStats.DeadLetter,
		ReconnectCount: transportStats.ReconnectCount, WebsocketRttMs: transportStats.WebsocketRTTMs,
		UnavailableMetrics: unavailable,
		HandlerMetrics: map[string]any{
			"availableSlots": m.availableSlots(), "draining": m.isDraining(),
			"effectiveConcurrency": m.currentSlotLimit(), "packagedSlots": m.options.Slots,
			"spoolItems": spoolStats.ActiveItems, "completionPendingBytes": outboxStats.PendingBytes,
			"droppedLogs": m.spool.Dropped(), "handlers": m.handlerMetricsSnapshot(),
		},
	}, nil
}

func (m *Manager) sampleCPUPercent(now time.Time) *float64 {
	cpuTime, available := processCPUTime()
	if !available {
		return nil
	}
	m.diagnosticMu.Lock()
	defer m.diagnosticMu.Unlock()
	previousAt, previousCPU := m.lastDiagnosticAt, m.lastProcessCPUTime
	m.lastDiagnosticAt, m.lastProcessCPUTime = now, cpuTime
	if previousAt.IsZero() || cpuTime < previousCPU || !now.After(previousAt) {
		return nil
	}
	percent := float64(cpuTime-previousCPU) / float64(now.Sub(previousAt)) * 100 / float64(max(1, runtime.NumCPU()))
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return &percent
}

func (m *Manager) recordHandlerResult(name string, succeeded bool, duration time.Duration) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "unknown"
	}
	value, _ := m.handlerMetrics.LoadOrStore(name, &handlerMetric{})
	metric := value.(*handlerMetric)
	metric.runs.Add(1)
	if succeeded {
		metric.succeeded.Add(1)
	} else {
		metric.failed.Add(1)
	}
	nanos := duration.Nanoseconds()
	if nanos < 0 {
		nanos = 0
	}
	metric.totalDurationNanos.Add(nanos)
	for {
		previous := metric.maxDurationNanos.Load()
		if nanos <= previous || metric.maxDurationNanos.CompareAndSwap(previous, nanos) {
			break
		}
	}
}

func (m *Manager) handlerMetricsSnapshot() map[string]any {
	result := make(map[string]any)
	m.handlerMetrics.Range(func(key, value any) bool {
		name, ok := key.(string)
		metric, metricOK := value.(*handlerMetric)
		if !ok || !metricOK {
			return true
		}
		result[name] = map[string]any{
			"runs": metric.runs.Load(), "succeeded": metric.succeeded.Load(), "failed": metric.failed.Load(),
			"totalDurationMs": time.Duration(metric.totalDurationNanos.Load()).Milliseconds(),
			"maxDurationMs":   time.Duration(metric.maxDurationNanos.Load()).Milliseconds(),
		}
		return true
	})
	return result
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
		TotalSlots:     m.currentSlotLimit(),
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
	if command.ValidationError != "" {
		return protocol.CommandAckRequest{
			AgentID: m.options.AgentID, CommandID: command.ID,
			Status: protocol.CommandStatusFailed, Message: "invalid control command",
		}
	}
	switch command.Type {
	case protocol.CommandDrain:
		m.setDraining(true)
		status, message = protocol.CommandStatusCompleted, "agent draining"
	case protocol.CommandResume:
		m.setDraining(false)
		status, message = protocol.CommandStatusCompleted, "agent resumed"
	case protocol.CommandProfile:
		message = "profile queue is full"
		if m.profiler == nil {
			message = "profiling unavailable"
		}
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
	if wsprotocol.IsTenantMaintenance(err) {
		// The tenant is in maintenance: keep the tasks running instead of
		// cancelling them when the local lease runs out.
		now := time.Now()
		m.mu.Lock()
		for _, running := range m.running {
			m.holdLeaseLocked(running, now)
		}
		m.mu.Unlock()
		m.logger.Warn("tenant in maintenance; lease renewal deferred", "error", err)
		return
	}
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

func reportCounterIncrease(logger agentlogging.Logger, message string, observed *atomic.Uint64, current uint64) {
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
	if m.configurationRequired.Load() && m.configurationRevision.Load() <= 0 {
		return 0
	}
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
	available := m.currentSlotLimit() - len(m.running)
	if available < 0 {
		return 0
	}
	return available
}

func (m *Manager) currentSlotLimit() int {
	limit := int(m.slotLimit.Load())
	if limit <= 0 {
		return m.options.Slots
	}
	return limit
}

func (m *Manager) currentCapabilities() []string {
	registryCapabilities := m.options.Registry.Capabilities()
	if len(registryCapabilities) == 0 {
		return append([]string(nil), m.options.Capabilities...)
	}
	if len(m.options.Capabilities) == 0 {
		return registryCapabilities
	}
	allowed := make(map[string]struct{}, len(m.options.Capabilities))
	for _, capability := range m.options.Capabilities {
		allowed[strings.ToLower(strings.TrimSpace(capability))] = struct{}{}
	}
	result := make([]string, 0, len(registryCapabilities))
	for _, capability := range registryCapabilities {
		if _, ok := allowed[strings.ToLower(strings.TrimSpace(capability))]; ok {
			result = append(result, capability)
		}
	}
	return result
}

func boundedLogValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 {
		return value[:128] + "..."
	}
	return value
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
