package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"vogo-agent/internal/executor"
	"vogo-agent/internal/protocol"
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

func TestManagerCancellationCommandStopsAttempt(t *testing.T) {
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

func TestManagerResumeCommandLeavesDrainingState(t *testing.T) {
	api := newFakeAPI(protocol.TaskSpec{})
	manager, err := NewManager(testOptions(t, api, executor.NewEmptyRegistry()))
	if err != nil {
		t.Fatal(err)
	}
	manager.setDraining(true)
	manager.applyCommand(protocol.Command{ID: "resume:1", Type: protocol.CommandResume})
	if manager.isDraining() {
		t.Fatal("resume command must make the Agent poll for work again")
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.lastCommandAck.Status != protocol.CommandStatusCompleted {
		t.Fatalf("resume acknowledgement = %#v", api.lastCommandAck)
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
	go manager.startTask(lifecycle, spec)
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
	manager.startTask(lifecycle, protocol.TaskSpec{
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
	}
	if !strings.Contains(output.String(), "log spool dropped entries") {
		t.Fatalf("spool eviction was silent: %s", output.String())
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
	completeFailures int
	logErrors        []error
	logErrorFor      func(protocol.LogsRequest) error
	startEntered     chan struct{}
	startRelease     chan struct{}
}

func newFakeAPI(task protocol.TaskSpec) *fakeAPI { return &fakeAPI{task: task} }

func (f *fakeAPI) Register(context.Context, protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registerCalls++
	return protocol.RegisterResponse{
		Accepted: true, HeartbeatIntervalSeconds: 1, LeaseTTLSeconds: 30,
		MaxLogChunkBytes: protocol.MaxLogChunkBytes,
	}, nil
}
func (f *fakeAPI) Heartbeat(_ context.Context, request protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastHeartbeat = request
	commands := append([]protocol.Command(nil), f.commands...)
	f.commands = nil
	return protocol.HeartbeatResponse{Commands: commands}, nil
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
func (f *fakeAPI) Start(context.Context, protocol.StartRequest) error {
	f.mu.Lock()
	f.startCalls++
	entered, release := f.startEntered, f.startRelease
	f.mu.Unlock()
	if entered != nil {
		close(entered)
	}
	if release != nil {
		<-release
	}
	return nil
}
func (f *fakeAPI) Renew(_ context.Context, req protocol.RenewRequest) (protocol.RenewResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renewCalls++
	items := make([]protocol.RenewResult, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, protocol.RenewResult{AttemptID: item.AttemptID, Accepted: true, LeaseExpiresAt: time.Now().Add(time.Second)})
	}
	return protocol.RenewResponse{Items: items}, nil
}
func (f *fakeAPI) UploadLogs(_ context.Context, req protocol.LogsRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(req.Chunks) > 0 {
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
		AgentID: "agent-a", ExecutorGroup: "default", Version: "test", Slots: 1,
		Capabilities: []string{"fake"}, HeartbeatInterval: 25 * time.Millisecond,
		LeaseRenewInterval: 30 * time.Millisecond, LongPollTimeout: 20 * time.Millisecond,
		ShutdownTimeout: 100 * time.Millisecond, LogChunkBytes: 64,
		SpoolDir: t.TempDir(), CompletionDir: t.TempDir(), SpoolMaxBytes: 16 * 1024,
		CompletionMaxBytes: 16 * 1024, DeadLetterMaxBytes: 16 * 1024, API: api, Registry: registry,
	}
}
