package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	wsprotocol "vogo-agent-client/protocol"
	"vogo-task-agent/internal/executor"
	"vogo-task-agent/internal/protocol"
)

func TestManagerStartsRenewsCompletesAndUploadsLogs(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{
		ExecutionID:    "execution-a",
		JobID:          "job-a",
		AttemptID:      "attempt-a",
		LeaseToken:     "lease-a",
		HandlerName:    "fake",
		TimeoutSeconds: 3,
		LeaseExpiresAt: time.Now().Add(time.Second),
	})
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	_ = manager.Run(ctx)

	api.mu.Lock()
	defer api.mu.Unlock()
	if api.registerCalls != 1 || api.startCalls != 1 || api.renewCalls == 0 || api.completeCalls != 1 || api.logCalls == 0 {
		t.Fatalf("unexpected lifecycle calls: register=%d start=%d renew=%d complete=%d logs=%d", api.registerCalls, api.startCalls, api.renewCalls, api.completeCalls, api.logCalls)
	}
	if api.lastComplete.Status != protocol.StatusSucceeded {
		t.Fatalf("unexpected completion: %#v", api.lastComplete)
	}
	if len(api.uploadedChunks) == 0 || api.uploadedChunks[0].Seq != 1 {
		t.Fatalf("Agent log sequence must start at one: %#v", api.uploadedChunks)
	}
}

func TestManagerAppliesRemoteConfigurationAndBuildsDiagnosticReport(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{
		Revision: 7,
		Changed:  true,
		Settings: map[string]any{
			"diagnosticIntervalSeconds": float64(5), "maxConcurrency": float64(1),
		},
	}
	rtt := int64(17)
	api.transportStats = protocol.TransportStats{ReconnectCount: 3, WebsocketRTTMs: &rtt}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.syncConfiguration(context.Background()); err != nil {
		t.Fatal(err)
	}
	if manager.configurationRevision.Load() != 7 || manager.currentDiagnosticInterval() != 5*time.Second {
		t.Fatalf("remote configuration was not applied: revision=%d interval=%s", manager.configurationRevision.Load(), manager.currentDiagnosticInterval())
	}
	remoteSettings := manager.RemoteSettings()
	if remoteSettings["maxConcurrency"] != float64(1) {
		t.Fatalf("current remote setting was not retained by the Agent: %#v", remoteSettings)
	}
	remoteSettings["maxConcurrency"] = float64(99)
	if manager.RemoteSettings()["maxConcurrency"] != float64(1) {
		t.Fatal("remote settings escaped without a defensive copy")
	}
	if _, err = manager.spool.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 1, Content: "queued"}); err != nil {
		t.Fatal(err)
	}
	report, err := manager.collectDiagnosticReport()
	if err != nil {
		t.Fatal(err)
	}
	if report.Goroutines <= 0 || report.SpoolBytes <= 0 || report.ReconnectCount != 3 || report.WebsocketRttMs == nil || *report.WebsocketRttMs != 17 {
		t.Fatalf("diagnostic report is incomplete: %#v", report)
	}
	if err = manager.sendDiagnostic(context.Background()); err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.configCalls != 1 || api.diagnosticCalls != 1 || api.lastDiagnostic.CollectedAt == "" {
		t.Fatalf("configuration/diagnostic channels were not used: config=%d diagnostic=%d report=%#v", api.configCalls, api.diagnosticCalls, api.lastDiagnostic)
	}
}

func TestManagerCapsRemoteConcurrencyAtPackagedSlotsWithoutRejectingRevision(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{
		Revision: 8,
		Changed:  true,
		Settings: map[string]any{"maxConcurrency": float64(100)},
	}
	options := testOptions(t, api, executor.NewEmptyRegistry())
	options.Slots = 4
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}

	if err = manager.syncConfiguration(context.Background()); err != nil {
		t.Fatalf("a cluster-wide concurrency ceiling above local capacity rejected the whole revision: %v", err)
	}
	if manager.configurationRevision.Load() != 8 {
		t.Fatalf("capped remote concurrency did not advance revision: %d", manager.configurationRevision.Load())
	}
	if manager.currentSlotLimit() != 4 || manager.availableSlots() != 4 {
		t.Fatalf("effective concurrency limit=%d available=%d want packaged slots=4", manager.currentSlotLimit(), manager.availableSlots())
	}
	report, err := manager.collectDiagnosticReport()
	if err != nil {
		t.Fatal(err)
	}
	if report.HandlerMetrics["effectiveConcurrency"] != 4 || report.HandlerMetrics["packagedSlots"] != 4 {
		t.Fatalf("diagnostics do not expose the capped concurrency contract: %#v", report.HandlerMetrics)
	}
}

func TestManagerDoesNotPullUntilInitialRemoteConfigurationIsApplied(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	_ = manager.Run(ctx)

	api.mu.Lock()
	defer api.mu.Unlock()
	if api.configCalls == 0 {
		t.Fatal("Agent did not attempt the required initial configuration synchronization")
	}
	if api.pullCalls != 0 {
		t.Fatalf("Agent pulled %d times before any valid remote configuration revision was applied", api.pullCalls)
	}
	if api.lastHeartbeat.AvailableSlots != 0 {
		t.Fatalf("Agent advertised %d available slots before initial configuration was applied", api.lastHeartbeat.AvailableSlots)
	}
}

func TestManagerRejectsInvalidRemoteDiagnosticIntervalWithoutAdvancingRevision(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{
		Revision: 2, Changed: true, Settings: map[string]any{"diagnosticIntervalSeconds": float64(1)},
	}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.syncConfiguration(context.Background()); err == nil {
		t.Fatal("invalid remote diagnostic interval was accepted")
	}
	if manager.configurationRevision.Load() != 0 || manager.currentDiagnosticInterval() != 30*time.Second {
		t.Fatalf("invalid remote configuration mutated state: revision=%d interval=%s", manager.configurationRevision.Load(), manager.currentDiagnosticInterval())
	}
}

func TestManagerRejectsUnknownRemoteConfigurationField(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{
		Revision: 2, Changed: true, Settings: map[string]any{"futureUnreviewedPolicy": true},
	}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.syncConfiguration(context.Background()); err == nil {
		t.Fatal("unknown remote Task Agent field was accepted without an explicit implementation")
	}
	if manager.configurationRevision.Load() != 0 {
		t.Fatal("rejected unknown setting advanced the live revision")
	}
}

func TestManagerHotConfigurationAppliesConcurrencyAndRegistry(t *testing.T) {
	root := t.TempDir()
	registry, err := executor.NewRegistry(executor.RegistryOptions{
		Enabled: []string{"go", "http"},
		Scripts: executor.ScriptOptions{WorkspaceRoot: filepath.Join(root, "workspace"), StateRoot: filepath.Join(root, "state")},
	})
	if err != nil {
		t.Fatal(err)
	}
	api := newFakeAPI(protocol.TaskSpec{})
	api.configResponse = protocol.ConfigGetResponse{Revision: 9, Changed: true, Settings: map[string]any{
		"maxConcurrency": float64(2),
		"handlers":       map[string]any{"enabled": []any{"go"}, "maxOutputBytes": float64(2048), "killGraceSeconds": float64(1)},
		"http":           map[string]any{"timeoutSeconds": float64(5), "maxResponseBytes": float64(4096), "allowedCidrs": []any{"127.0.0.0/8"}},
		"runtime":        map[string]any{"maxExecutionSeconds": float64(60), "maxPayloadBytes": float64(4096)},
	}}
	options := testOptions(t, api, registry)
	options.Slots = 4
	options.Capabilities = []string{"go", "http"}
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.syncConfiguration(context.Background()); err != nil {
		t.Fatal(err)
	}
	if manager.currentSlotLimit() != 2 || manager.availableSlots() != 2 {
		t.Fatalf("hot maximum concurrency was not applied: limit=%d available=%d", manager.currentSlotLimit(), manager.availableSlots())
	}
	if _, ok := registry.Get("http"); ok {
		t.Fatal("hot handler disable was not applied")
	}
	if capabilities := manager.currentCapabilities(); len(capabilities) != 1 || capabilities[0] != "go" {
		t.Fatalf("hot handler capability advertisement was not updated: %v", capabilities)
	}

	api.configResponse = protocol.ConfigGetResponse{Revision: 10, Changed: true, Settings: map[string]any{"server": map[string]any{"url": "wss://other"}}}
	if err = manager.syncConfiguration(context.Background()); err == nil {
		t.Fatal("immutable Server identity and transport settings were accepted as a hot update")
	}
	if manager.configurationRevision.Load() != 9 || manager.currentSlotLimit() != 2 {
		t.Fatal("rejected hot update partially mutated live Agent state")
	}
}

func TestInvalidControlCommandReturnsFailedAck(t *testing.T) {
	manager, err := NewManager(testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	ack := manager.prepareCommandAck(protocol.Command{ID: "command-a", ValidationError: "wire payload is invalid"})
	if ack.CommandID != "command-a" || ack.Status != protocol.CommandStatusFailed || strings.Contains(ack.Message, "wire payload") {
		t.Fatalf("invalid control did not produce a sanitized failed ACK: %#v", ack)
	}
}

func TestDiagnosticUsesRealQueueDepthOptionalMetricsAndHandlerOutcome(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.transportStats = protocol.TransportStats{QueueDepth: 4}
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	manager.commandAcks <- protocol.CommandAckRequest{CommandID: "queued-ack"}
	lifecycle, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.startTask(lifecycle, lifecycle, protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "fake", LeaseExpiresAt: time.Now().Add(time.Minute),
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		api.mu.Lock()
		complete := api.completeCalls
		api.mu.Unlock()
		if complete > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	report, err := manager.collectDiagnosticReport()
	if err != nil {
		t.Fatal(err)
	}
	if report.QueueDepth != 5 {
		t.Fatalf("queue depth=%d want transport(4)+command ACK(1)", report.QueueDepth)
	}
	if report.MemoryBytes != nil && *report.MemoryBytes <= 0 {
		t.Fatalf("process RSS must be positive when available: %#v", report.MemoryBytes)
	}
	if !slices.Contains(report.UnavailableMetrics, "websocketRttMs") {
		t.Fatalf("unsampled WebSocket RTT was not marked unavailable: %#v", report.UnavailableMetrics)
	}
	handlers, ok := report.HandlerMetrics["handlers"].(map[string]any)
	if !ok {
		t.Fatalf("handler metrics missing: %#v", report.HandlerMetrics)
	}
	fake, ok := handlers["fake"].(map[string]any)
	if !ok || fake["succeeded"] != uint64(1) || fake["failed"] != uint64(0) || fake["totalDurationMs"].(int64) <= 0 {
		t.Fatalf("handler outcome/duration metrics are incomplete: %#v", handlers)
	}
	empty, err := json.Marshal(protocol.DiagnosticReport{
		CollectedAt:        time.Now().Format(time.RFC3339Nano),
		UnavailableMetrics: []string{"cpuPercent", "memoryBytes", "diskFreeBytes", "openFds", "websocketRttMs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(empty), `"cpuPercent":`) || strings.Contains(string(empty), `"memoryBytes":`) || strings.Contains(string(empty), `"openFds":`) {
		t.Fatalf("unavailable metrics were serialized as fabricated zero values: %s", empty)
	}
	if !strings.Contains(string(empty), `"unavailableMetrics"`) {
		t.Fatalf("unavailable metric metadata was not serialized: %s", empty)
	}
}

func TestHandlerThirdPartyErrorUsesLoggerWithoutTaskPayload(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	api := newFakeAPI(protocol.TaskSpec{})
	registry := executor.NewEmptyRegistry()
	registry.Register("failure", failureHandler{})
	options := testOptions(t, api, registry)
	options.Logger = logger
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	const payloadSecret = "payload-secret-must-not-be-logged"
	manager.startTask(context.Background(), context.Background(), protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "failure", Payload: json.RawMessage(`{"secret":"` + payloadSecret + `"}`),
		LeaseExpiresAt: time.Now().Add(time.Minute),
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		api.mu.Lock()
		complete := api.completeCalls
		api.mu.Unlock()
		if complete > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	manager.workers.Wait()
	if !strings.Contains(output.String(), "third-party connection refused") {
		t.Fatalf("original handler error did not reach the Agent logger: %s", output.String())
	}
	if strings.Contains(output.String(), payloadSecret) {
		t.Fatalf("task payload leaked into Agent logger: %s", output.String())
	}
}

func TestCompletionIsNormalizedBeforeDurableDelivery(t *testing.T) {
	request := normalizeCompletion(protocol.CompleteRequest{
		Output: strings.Repeat("\x00", protocol.MaxCompletionOutputBytes) + string([]byte{0xff}),
		Error:  strings.Repeat("e", protocol.MaxCompletionErrorBytes) + "\x00" + string([]byte{0xff}),
	})
	if len(request.Error) != protocol.MaxCompletionErrorBytes {
		t.Fatalf("completion error bytes=%d want=%d", len(request.Error), protocol.MaxCompletionErrorBytes)
	}
	raw, err := json.Marshal([]string{request.Output, request.Error})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > protocol.MaxCompletionJSONBytes || !request.OutputTruncated {
		t.Fatalf("completion was not normalized to the Server JSON budget: bytes=%d truncated=%t", len(raw), request.OutputTruncated)
	}
	if !utf8.ValidString(request.Output) || !utf8.ValidString(request.Error) ||
		strings.ContainsRune(request.Output, '\x00') || strings.ContainsRune(request.Error, '\x00') {
		t.Fatalf("completion contains text PostgreSQL cannot persist: outputValid=%t errorValid=%t outputNUL=%t errorNUL=%t",
			utf8.ValidString(request.Output), utf8.ValidString(request.Error),
			strings.ContainsRune(request.Output, '\x00'), strings.ContainsRune(request.Error, '\x00'))
	}
}

func TestCompletionReplayPreservesStoredRequest(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	request := normalizeCompletion(protocol.CompleteRequest{
		AttemptID: "current", LeaseToken: "1", Status: protocol.StatusSucceeded,
		Output: "output\x00" + string([]byte{0xff}),
	})
	if _, err = manager.completionOutbox.Enqueue(request); err != nil {
		t.Fatal(err)
	}
	manager.replayCompletions(context.Background())
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.completeCalls != 1 || api.lastComplete != request {
		t.Fatalf("stored completion changed during replay: calls=%d", api.completeCalls)
	}
}

func TestRegistrationTimingUsesServerLeaseTTLWithRenewalMargin(t *testing.T) {
	heartbeat, renew, err := registrationIntervals(
		30*time.Second,
		5*time.Second,
		protocol.RegisterResponse{Accepted: true, HeartbeatIntervalSeconds: 2, LeaseTTLSeconds: 5},
	)
	if err != nil {
		t.Fatal(err)
	}
	if heartbeat != 2*time.Second {
		t.Fatalf("heartbeat interval = %s, want server interval 2s", heartbeat)
	}
	if renew != 5*time.Second/3 {
		t.Fatalf("renew interval = %s, want one third of the 5s lease TTL", renew)
	}
	if _, _, err = registrationIntervals(time.Second, time.Second, protocol.RegisterResponse{Accepted: true}); err == nil {
		t.Fatal("accepted registration without server timing must be rejected")
	}
}

func TestRegistrationRejectsUnsupportedLogChunkSize(t *testing.T) {
	response := protocol.RegisterResponse{Accepted: true, MaxLogChunkBytes: 4096}
	if err := validateRegistrationLogChunkSize(4096, response); err != nil {
		t.Fatalf("server-supported log chunk size rejected: %v", err)
	}
	if err := validateRegistrationLogChunkSize(8192, response); err == nil {
		t.Fatal("Agent log chunk size above the advertised server limit accepted")
	}
	if err := validateRegistrationLogChunkSize(1024, protocol.RegisterResponse{Accepted: true}); err == nil {
		t.Fatal("registration without a log chunk limit accepted")
	}
}

func TestManagerRejectsSlotsAboveProtocolLimit(t *testing.T) {
	options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
	options.Slots = 1001
	if _, err := NewManager(options); err == nil {
		t.Fatal("manager accepted slots above the heartbeat and renewal batch limit")
	}
}

func TestManagerRejectsLogChunkTooSmallForUTF8Progress(t *testing.T) {
	for size := 1; size < utf8.UTFMax; size++ {
		options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
		options.LogChunkBytes = size
		if _, err := NewManager(options); err == nil {
			t.Fatalf("manager accepted log chunk size %d that cannot hold one UTF-8 rune", size)
		}
	}
}

func TestManagerAgentIDMatchesServerHeaderContract(t *testing.T) {
	for _, invalid := range []string{"", "任务Agent", "agent one", strings.Repeat("a", 129)} {
		options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
		options.AgentID = invalid
		if _, err := NewManager(options); err == nil {
			t.Fatalf("invalid programmatic Agent ID %q accepted", invalid)
		}
	}
	for _, valid := range []string{"a", strings.Repeat("a", 128)} {
		options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
		options.AgentID = valid
		if _, err := NewManager(options); err != nil {
			t.Fatalf("valid programmatic Agent ID length %d rejected: %v", len(valid), err)
		}
	}
}

func TestManagerRejectsRegistrationMetadataAboveProtocolLimits(t *testing.T) {
	options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
	options.Labels = make(map[string]string, 65)
	for index := 0; index < 65; index++ {
		options.Labels[fmt.Sprintf("label-%d", index)] = "value"
	}
	if _, err := NewManager(options); err == nil {
		t.Fatal("manager accepted labels above the registration limit")
	}
	options.Labels = map[string]string{strings.Repeat("k", 129): "value"}
	if _, err := NewManager(options); err == nil {
		t.Fatal("manager accepted an oversized label key")
	}
	options.Labels = map[string]string{"key": strings.Repeat("v", 513)}
	if _, err := NewManager(options); err == nil {
		t.Fatal("manager accepted an oversized label value")
	}
	options.Labels = map[string]string{"region": "local"}
	options.Capabilities = make([]string, 33)
	for index := range options.Capabilities {
		options.Capabilities[index] = "http"
	}
	if _, err := NewManager(options); err == nil {
		t.Fatal("manager accepted capabilities above the registration limit")
	}
}

func TestManagerControlChannelCancellationCommandStopsAttempt(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{
		ExecutionID:    "execution-a",
		JobID:          "job-a",
		AttemptID:      "attempt-a",
		LeaseToken:     "lease-a",
		HandlerName:    "blocking",
		TimeoutSeconds: 5,
		LeaseExpiresAt: time.Now().Add(time.Second),
	})
	api.commands = []protocol.Command{{ID: "command-a", Type: protocol.CommandCancel, AttemptID: "attempt-a"}}
	registry := executor.NewEmptyRegistry()
	registry.Register("blocking", blockingHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
	defer cancel()
	_ = manager.Run(ctx)

	api.mu.Lock()
	defer api.mu.Unlock()
	if api.lastComplete.Status != protocol.StatusCancelled || api.commandAckCalls == 0 {
		t.Fatalf("cancel command was not applied: complete=%#v acks=%d", api.lastComplete, api.commandAckCalls)
	}
	if api.lastCommandAck.Status != protocol.CommandStatusAccepted {
		t.Fatalf("cancel acknowledgement should mean accepted, got %#v", api.lastCommandAck)
	}
}

func TestProfileCommandIsRejectedWhenTheAPICannotUploadProfiles(t *testing.T) {
	manager, err := NewManager(testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	command := protocol.Command{ID: "profile:1", Type: protocol.CommandProfile, ProfileTypes: []string{"heap"}}
	if manager.submitProfile(command) {
		t.Fatal("an API without profile upload must not queue profile commands")
	}
	ack := manager.prepareCommandAck(command)
	if ack.Status != protocol.CommandStatusFailed || ack.Message != "profiling unavailable" {
		t.Fatalf("profile acknowledgement without profiling = %#v", ack)
	}
}

func TestManagerResumeCommandLeavesDrainingState(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	manager.setDraining(true)
	ack := manager.prepareCommandAck(protocol.Command{ID: "resume:1", Type: protocol.CommandResume})
	if manager.isDraining() {
		t.Fatal("resume command must make the Agent poll for work again")
	}
	if ack.Status != protocol.CommandStatusCompleted {
		t.Fatalf("resume acknowledgement = %#v", ack)
	}
}

func TestCommandBurstIsAppliedWithoutWaitingForAcknowledgementRPC(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.commandStream = make(chan protocol.Command, protocol.MaxControlCommands)
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < protocol.MaxControlCommands; index++ {
		api.commandStream <- protocol.Command{ID: fmt.Sprintf("drain:%d", index), Type: protocol.CommandDrain}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go manager.commandLoop(ctx)
	deadline := time.Now().Add(time.Second)
	for len(manager.commandAcks) < protocol.MaxControlCommands && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(manager.commandAcks) != protocol.MaxControlCommands || !manager.isDraining() {
		t.Fatalf("control burst blocked before local application: queued=%d draining=%t", len(manager.commandAcks), manager.isDraining())
	}
}

func TestManagerDoesNotRenewOrReportAttemptBeforeStartAck(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.startEntered = make(chan struct{})
	api.startRelease = make(chan struct{})
	registry := executor.NewEmptyRegistry()
	registry.Register("blocking", blockingHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, cancel := context.WithCancel(context.Background())
	defer cancel()
	spec := protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "blocking", TimeoutSeconds: 3, LeaseExpiresAt: time.Now().Add(3 * time.Second),
	}
	go manager.startTask(lifecycle, lifecycle, spec)
	select {
	case <-api.startEntered:
	case <-time.After(time.Second):
		t.Fatal("start acknowledgement call was not reached")
	}
	renewCtx, stopRenew := context.WithCancel(context.Background())
	go manager.renewLoop(renewCtx)
	time.Sleep(80 * time.Millisecond)
	stopRenew()
	if got := manager.runningSnapshot(); len(got) != 0 || manager.availableSlots() != 0 {
		t.Fatalf("pending start must reserve a slot without being reported as running: snapshot=%#v slots=%d", got, manager.availableSlots())
	}
	api.mu.Lock()
	renewCalls := api.renewCalls
	api.mu.Unlock()
	if renewCalls != 0 {
		t.Fatalf("pending start was renewed before server acknowledgement: calls=%d", renewCalls)
	}
	close(api.startRelease)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(manager.runningSnapshot()) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	manager.renew(context.Background())
	api.mu.Lock()
	renewCalls = api.renewCalls
	api.mu.Unlock()
	if renewCalls != 1 || len(manager.runningSnapshot()) != 1 {
		t.Fatalf("acknowledged attempt did not become renewable: calls=%d snapshot=%#v", renewCalls, manager.runningSnapshot())
	}
	cancel()
	manager.waitForWorkers()
}

func TestRenewUpdatesAcceptedLeaseAndImmediatelyCancelsRejectedLease(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	renewedAt := time.Now().Add(time.Minute).UTC()
	api.renewResponse = &protocol.RenewResponse{Items: []protocol.RenewResult{
		{AttemptID: "accepted", Accepted: true, LeaseExpiresAt: &renewedAt},
		{AttemptID: "rejected", Accepted: false, Reason: "stale lease"},
	}}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	acceptedCtx, cancelAccepted := context.WithCancel(context.Background())
	defer cancelAccepted()
	rejectedCtx, cancelRejected := context.WithCancel(context.Background())
	defer cancelRejected()
	manager.running["accepted"] = &runningAttempt{
		spec:   protocol.TaskSpec{AttemptID: "accepted", LeaseToken: "lease-a"},
		cancel: cancelAccepted, leaseExpires: time.Now().Add(30 * time.Second), active: true,
	}
	manager.running["rejected"] = &runningAttempt{
		spec:   protocol.TaskSpec{AttemptID: "rejected", LeaseToken: "lease-b"},
		cancel: cancelRejected, leaseExpires: time.Now().Add(30 * time.Second), active: true,
	}

	manager.renew(context.Background())

	select {
	case <-rejectedCtx.Done():
	default:
		t.Fatal("rejected renewal did not cancel its running attempt immediately")
	}
	select {
	case <-acceptedCtx.Done():
		t.Fatal("accepted renewal cancelled its running attempt")
	default:
	}
	manager.mu.Lock()
	actualExpiry := manager.running["accepted"].leaseExpires
	manager.mu.Unlock()
	if !actualExpiry.Equal(renewedAt) {
		t.Fatalf("accepted renewal expiry = %s, want %s", actualExpiry, renewedAt)
	}
}

func TestManagerReplaysPersistedCompletionUntilAck(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "fake", TimeoutSeconds: 3, LeaseExpiresAt: time.Now().Add(3 * time.Second),
	})
	api.completeFailures = 1
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = manager.Run(ctx)

	api.mu.Lock()
	defer api.mu.Unlock()
	if api.completeCalls < 2 || api.lastComplete.Status != protocol.StatusSucceeded {
		t.Fatalf("completion was abandoned before acknowledgement: calls=%d complete=%#v", api.completeCalls, api.lastComplete)
	}
}

func TestShutdownLeavesFailedCompletionPersistedWithoutOccupyingSlot(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "fake", TimeoutSeconds: 3, LeaseExpiresAt: time.Now().Add(3 * time.Second),
	})
	api.completeFailures = 100
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	_ = manager.Run(ctx)
	stats, err := manager.completionOutbox.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pending != 1 || stats.DeadLetter != 0 || manager.availableSlots() != 1 {
		t.Fatalf("shutdown must retain a retryable completion without holding the slot: stats=%#v slots=%d", stats, manager.availableSlots())
	}
}

func TestCompletionOutboxCapacityAppliesPollingAndHeartbeatBackpressure(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	options := testOptions(t, api, executor.NewEmptyRegistry())
	options.CompletionMaxBytes = 1
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	id, err := manager.completionOutbox.Enqueue(protocol.CompleteRequest{AttemptID: "pending-a", LeaseToken: "lease-a"})
	if err != nil {
		t.Fatal(err)
	}
	if slots := manager.availableSlots(); slots != 0 {
		t.Fatalf("completion backlog must stop new work, available slots = %d", slots)
	}
	manager.sendHeartbeat(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	_ = manager.pullLoop(ctx, ctx)
	api.mu.Lock()
	request, pullCalls := api.lastHeartbeat, api.pullCalls
	api.mu.Unlock()
	if request.AvailableSlots != 0 || pullCalls != 0 {
		t.Fatalf("backpressure was not advertised/enforced: heartbeat=%#v pullCalls=%d", request, pullCalls)
	}
	if err = manager.completionOutbox.Ack(id); err != nil {
		t.Fatal(err)
	}
	if slots := manager.availableSlots(); slots != 1 {
		t.Fatalf("acknowledging backlog must clear backpressure, available slots = %d", slots)
	}
}

func TestCompletionDeliveryFailureDoesNotOccupyRunSlot(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.completeFailures = 100
	registry := executor.NewEmptyRegistry()
	registry.Register("fake", fakeHandler{})
	manager, err := NewManager(testOptions(t, api, registry))
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.startTask(lifecycle, lifecycle, protocol.TaskSpec{
		ExecutionID: "execution-a", JobID: "job-a", AttemptID: "attempt-a", LeaseToken: "lease-a",
		HandlerName: "fake", TimeoutSeconds: 3, LeaseExpiresAt: time.Now().Add(3 * time.Second),
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && manager.availableSlots() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if manager.availableSlots() != 1 {
		t.Fatal("persisted completion delivery failure must release the execution slot")
	}
}

func TestManagerWarnsWhenLogSpoolDropsEntries(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	api := newFakeAPI(protocol.TaskSpec{})
	options := testOptions(t, api, executor.NewEmptyRegistry())
	options.Logger = logger
	options.SpoolMaxBytes = 300
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	running := &runningAttempt{spec: protocol.TaskSpec{AttemptID: "attempt-a"}}
	attemptLogger := &attemptLogger{manager: manager, running: running}
	for index := 0; index < 4; index++ {
		_ = attemptLogger.Write(protocol.StreamStdout, bytes.Repeat([]byte("x"), 100))
		// Each write is spooled as its own chunk once the coalescing window expires.
		attemptLogger.Flush()
	}
	if !strings.Contains(output.String(), "log spool dropped entries") {
		t.Fatalf("spool eviction was silent: %s", output.String())
	}
}

// 修复前 Agent 不限制单个尝试的日志总量：无限输出的脚本会持续写本地队列并上传，Server 只能逐块丢弃。
// 修复后上传到越过 Server 上限的那一块为止（Server 据此记一条截断提示），之后的输出不再进入本地队列。
func TestAttemptLoggerStopsAtServerAttemptLogLimit(t *testing.T) {
	var output bytes.Buffer
	options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
	options.Logger = slog.New(slog.NewTextHandler(&output, nil))
	options.LogChunkBytes = protocol.MaxLogChunkBytes
	options.SpoolMaxBytes = 32 * 1024 * 1024
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	running := &runningAttempt{spec: protocol.TaskSpec{AttemptID: "attempt-a"}}
	logger := &attemptLogger{manager: manager, running: running}
	const limit = 10 * 1024 * 1024
	if err = logger.Write(protocol.StreamStdout, bytes.Repeat([]byte("x"), limit+2*protocol.MaxLogChunkBytes)); err != nil {
		t.Fatal(err)
	}
	if err = logger.Write(protocol.StreamStderr, []byte("after the limit")); err != nil {
		t.Fatal(err)
	}
	// 每块计内容加 256 字节开销：10 MiB 能放下 159 块整块，第 160 块越过上限后仍上传一次，此后全部丢弃。
	chunkCharge := protocol.MaxLogChunkBytes + 256
	if got, want := running.lastLogSeq.Load(), uint64(limit/chunkCharge+1); got != want {
		t.Fatalf("attempt logger spooled %d chunks, want %d", got, want)
	}
	if strings.Count(output.String(), "attempt log limit reached") != 1 {
		t.Fatalf("the limit warning must be logged exactly once: %s", output.String())
	}
}

func TestAttemptLoggerNormalizesTextBeforeDurableSpool(t *testing.T) {
	options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
	options.LogChunkBytes = utf8.UTFMax
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	running := &runningAttempt{spec: protocol.TaskSpec{AttemptID: "attempt-a"}}
	logger := &attemptLogger{manager: manager, running: running}
	if err = logger.Write(protocol.StreamStdout, append([]byte("🙂a\x00"), 0xff)); err != nil {
		t.Fatal(err)
	}
	logger.Close()
	entries, err := manager.spool.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	combined := ""
	for _, entry := range entries {
		if len(entry.Chunk.Content) > options.LogChunkBytes || !utf8.ValidString(entry.Chunk.Content) || strings.ContainsRune(entry.Chunk.Content, '\x00') {
			t.Fatalf("spooled log chunk is not bounded PostgreSQL-safe UTF-8: %#v", entry.Chunk)
		}
		combined += entry.Chunk.Content
	}
	if combined != normalizeProtocolText(string(append([]byte("🙂a\x00"), 0xff))) || !strings.Contains(combined, `\0`) {
		t.Fatalf("spooled log is not PostgreSQL-safe: %#v", entries)
	}
}

func TestPermanentLogRejectionDoesNotBlockLaterLogs(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.logErrors = []error{permanentTestError{}}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = manager.spool.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 1, Content: "rejected"}); err != nil {
		t.Fatal(err)
	}
	manager.flushLogs(context.Background())
	entries, err := manager.spool.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 || manager.spool.Dropped() != 1 {
		t.Fatalf("permanently rejected batch blocked the spool: entries=%#v dropped=%d", entries, manager.spool.Dropped())
	}
	if _, err = manager.spool.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 2, Content: "later"}); err != nil {
		t.Fatal(err)
	}
	manager.flushLogs(context.Background())
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.uploadedChunks) != 1 || api.uploadedChunks[0].Seq != 2 {
		t.Fatalf("later logs did not progress after permanent rejection: %#v", api.uploadedChunks)
	}
}

func TestPermanentLogRejectionInMixedBatchOnlyDeadLettersInvalidEntry(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.logErrorFor = func(request protocol.LogsRequest) error {
		for _, chunk := range request.Chunks {
			if chunk.Content == "stale" {
				return permanentTestError{}
			}
		}
		return nil
	}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	for sequence, content := range []string{"stale", "valid"} {
		if _, err = manager.spool.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: uint64(sequence + 1), Content: content}); err != nil {
			t.Fatal(err)
		}
	}

	manager.flushLogs(context.Background())
	entries, err := manager.spool.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	uploaded := append([]protocol.LogChunk(nil), api.uploadedChunks...)
	api.mu.Unlock()
	if len(entries) != 0 || manager.spool.Dropped() != 1 {
		t.Fatalf("mixed permanent rejection was not isolated: entries=%#v dropped=%d", entries, manager.spool.Dropped())
	}
	if len(uploaded) != 1 || uploaded[0].Content != "valid" {
		t.Fatalf("valid log in mixed batch was discarded: %#v", uploaded)
	}
}

func TestTemporaryLogFailureRetainsBatchForRetry(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	api.logErrors = []error{errors.New("temporary log failure")}
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = manager.spool.Enqueue(protocol.LogChunk{AttemptID: "attempt-a", Seq: 1, Content: "retry"}); err != nil {
		t.Fatal(err)
	}
	manager.flushLogs(context.Background())
	entries, err := manager.spool.Batch(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || manager.spool.Dropped() != 0 {
		t.Fatalf("temporary failure discarded logs: entries=%#v dropped=%d", entries, manager.spool.Dropped())
	}
	manager.flushLogs(context.Background())
	entries, err = manager.spool.Batch(10)
	if err != nil || len(entries) != 0 {
		t.Fatalf("retained log was not uploaded on retry: entries=%#v err=%v", entries, err)
	}
}

func TestLogUploadSplitsBatchesBeforeWebSocketFrameLimit(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	options := testOptions(t, api, executor.NewEmptyRegistry())
	options.SpoolMaxBytes = 16 * 1024 * 1024
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("\x00", 64*1024)
	for sequence := 0; sequence < 16; sequence++ {
		if _, err = manager.spool.Enqueue(protocol.LogChunk{
			AttemptID: "attempt-a", Seq: uint64(sequence + 1), Content: content,
		}); err != nil {
			t.Fatal(err)
		}
	}

	manager.flushLogs(context.Background())
	api.mu.Lock()
	requests := append([]protocol.LogsRequest(nil), api.logRequests...)
	api.mu.Unlock()
	if len(requests) < 2 {
		t.Fatalf("escaped log payload must be split before the WebSocket frame limit, requests=%d", len(requests))
	}
	for _, request := range requests {
		raw, marshalErr := json.Marshal(request)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if len(raw) > maxLogUploadPayloadBytes {
			t.Fatalf("log request exceeds safe WebSocket payload size: %d", len(raw))
		}
	}
	entries, batchErr := manager.spool.Batch(20)
	if batchErr != nil || len(entries) != 0 {
		t.Fatalf("split batches were not acknowledged: entries=%d err=%v", len(entries), batchErr)
	}
}

type permanentTestError struct{}

func (permanentTestError) Error() string   { return "permanent log rejection" }
func (permanentTestError) Permanent() bool { return true }

type fakeHandler struct{}

func (fakeHandler) Run(_ context.Context, _ protocol.TaskSpec, logger executor.Logger) executor.Result {
	_ = logger.Write(protocol.StreamStdout, []byte("hello"))
	time.Sleep(120 * time.Millisecond)
	return executor.Result{ExitCode: 0, Output: "ok"}
}

type blockingHandler struct{}

func (blockingHandler) Run(ctx context.Context, _ protocol.TaskSpec, _ executor.Logger) executor.Result {
	<-ctx.Done()
	return executor.Result{ExitCode: -1, Error: ctx.Err().Error()}
}

type failureHandler struct{}

func (failureHandler) Run(context.Context, protocol.TaskSpec, executor.Logger) executor.Result {
	return executor.Result{ExitCode: -1, Error: "third-party connection refused", Retryable: true}
}

type fakeAPI struct {
	mu               sync.Mutex
	task             protocol.TaskSpec
	pulled           bool
	commands         []protocol.Command
	registerCalls    int
	startCalls       int
	renewCalls       int
	completeCalls    int
	logCalls         int
	pullCalls        int
	commandAckCalls  int
	lastComplete     protocol.CompleteRequest
	lastCommandAck   protocol.CommandAckRequest
	lastHeartbeat    protocol.HeartbeatRequest
	uploadedChunks   []protocol.LogChunk
	logRequests      []protocol.LogsRequest
	completeFailures int
	logErrors        []error
	logErrorFor      func(protocol.LogsRequest) error
	startEntered     chan struct{}
	startRelease     chan struct{}
	renewResponse    *protocol.RenewResponse
	commandStream    chan protocol.Command
	configCalls      int
	diagnosticCalls  int
	configResponse   protocol.ConfigGetResponse
	lastDiagnostic   protocol.DiagnosticReport
	transportStats   protocol.TransportStats
	// registerErrors, startErrors and completeErrors are returned by the
	// next calls, one each, before the calls succeed; renewErr by every renewal.
	registerErrors []error
	startErrors    []error
	completeErrors []error
	renewErr       error
	startedAt      []time.Time
}

// popError returns and removes the first queued error; callers hold f.mu.
func popError(errs *[]error) error {
	if len(*errs) == 0 {
		return nil
	}
	err := (*errs)[0]
	*errs = (*errs)[1:]
	return err
}

func tenantMaintenanceError() error {
	return &wsprotocol.Error{Code: wsprotocol.CodeTenantMaintenance, Message: "租户维护中，只能查看、不能修改", Retryable: true}
}

func newFakeAPI(task protocol.TaskSpec) *fakeAPI {
	return &fakeAPI{
		task: task, commandStream: make(chan protocol.Command, 16),
		configResponse: protocol.ConfigGetResponse{Revision: 1, Changed: true, Settings: map[string]any{}},
	}
}

func (f *fakeAPI) Commands() <-chan protocol.Command { return f.commandStream }

func (f *fakeAPI) GetConfiguration(_ context.Context, request protocol.ConfigGetRequest) (protocol.ConfigGetResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.configCalls++
	if f.configResponse.Revision == 0 {
		return protocol.ConfigGetResponse{Revision: request.KnownRevision, Changed: false}, nil
	}
	return f.configResponse, nil
}

func (f *fakeAPI) ReportDiagnostic(_ context.Context, report protocol.DiagnosticReport) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diagnosticCalls++
	f.lastDiagnostic = report
	return nil
}

func (f *fakeAPI) TransportStats() protocol.TransportStats { return f.transportStats }

func (f *fakeAPI) Register(context.Context, protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registerCalls++
	if err := popError(&f.registerErrors); err != nil {
		return protocol.RegisterResponse{}, err
	}
	return protocol.RegisterResponse{
		Accepted: true, HeartbeatIntervalSeconds: 1, LeaseTTLSeconds: 30,
		MaxLogChunkBytes: protocol.MaxLogChunkBytes,
	}, nil
}
func (f *fakeAPI) Heartbeat(_ context.Context, request protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastHeartbeat = request
	return protocol.HeartbeatResponse{}, nil
}
func (f *fakeAPI) Pull(context.Context, protocol.PullRequest) (protocol.PullResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pullCalls++
	if f.pulled {
		return protocol.PullResponse{}, nil
	}
	f.pulled = true
	return protocol.PullResponse{Assignments: []protocol.TaskSpec{f.task}}, nil
}
func (f *fakeAPI) StartTask(_ context.Context, request protocol.StartRequest) error {
	f.mu.Lock()
	f.startCalls++
	f.startedAt = append(f.startedAt, request.StartedAt)
	if err := popError(&f.startErrors); err != nil {
		f.mu.Unlock()
		return err
	}
	entered, release := f.startEntered, f.startRelease
	commands := append([]protocol.Command(nil), f.commands...)
	f.commands = nil
	f.mu.Unlock()
	if entered != nil {
		close(entered)
	}
	if release != nil {
		<-release
	}
	for _, command := range commands {
		f.commandStream <- command
	}
	return nil
}
func (f *fakeAPI) Renew(_ context.Context, req protocol.RenewRequest) (protocol.RenewResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renewCalls++
	if f.renewErr != nil {
		return protocol.RenewResponse{}, f.renewErr
	}
	if f.renewResponse != nil {
		return *f.renewResponse, nil
	}
	items := make([]protocol.RenewResult, 0, len(req.Items))
	for _, item := range req.Items {
		expiresAt := time.Now().Add(time.Second)
		items = append(items, protocol.RenewResult{AttemptID: item.AttemptID, Accepted: true, LeaseExpiresAt: &expiresAt})
	}
	return protocol.RenewResponse{Items: items}, nil
}
func (f *fakeAPI) UploadLogs(_ context.Context, req protocol.LogsRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(req.Chunks) > 0 {
		f.logRequests = append(f.logRequests, req)
		f.logCalls++
		if len(f.logErrors) > 0 {
			err := f.logErrors[0]
			f.logErrors = f.logErrors[1:]
			return err
		}
		if f.logErrorFor != nil {
			if err := f.logErrorFor(req); err != nil {
				return err
			}
		}
		f.uploadedChunks = append(f.uploadedChunks, req.Chunks...)
	}
	return nil
}
func (f *fakeAPI) Complete(_ context.Context, req protocol.CompleteRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completeCalls++
	f.lastComplete = req
	if err := popError(&f.completeErrors); err != nil {
		return err
	}
	if f.completeCalls <= f.completeFailures {
		return errors.New("temporary completion failure")
	}
	return nil
}
func (f *fakeAPI) AckCommand(_ context.Context, req protocol.CommandAckRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commandAckCalls++
	f.lastCommandAck = req
	return nil
}

func testOptions(t *testing.T, api API, registry *executor.Registry) Options {
	t.Helper()
	return Options{
		AgentID: "agent-a", Environment: "default", Version: "test", Slots: 1,
		Capabilities: []string{"fake"}, HeartbeatInterval: 25 * time.Millisecond,
		LeaseRenewInterval: 30 * time.Millisecond, LongPollTimeout: 20 * time.Millisecond,
		ShutdownTimeout: 100 * time.Millisecond, LogChunkBytes: 64,
		SpoolDir: t.TempDir(), CompletionDir: t.TempDir(), SpoolMaxBytes: 16 * 1024,
		CompletionMaxBytes: 16 * 1024, DeadLetterMaxBytes: 16 * 1024, API: api, Registry: registry,
	}
}
