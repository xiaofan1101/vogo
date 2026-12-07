package profiling

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	agentlogging "vogo-agent-client/logging"
	"vogo-task-agent/internal/protocol"
)

const (
	// queueSize matches the Server's limit of in-flight collections per tenant.
	queueSize = 5
	// seenRetention keeps handled command IDs so that a resent command is not
	// collected twice; the Server stops resending once the collection starts.
	seenRetention = 15 * time.Minute
	callTimeout   = 30 * time.Second
	// reportTimeout bounds the failure report sent while the Agent stops.
	reportTimeout = 5 * time.Second
	// maxErrorBytes bounds the failure reason sent to the Server.
	maxErrorBytes = 512
)

// API is the Server side of a profile collection.
type API interface {
	AckCommand(context.Context, protocol.CommandAckRequest) error
	UploadProfileChunk(context.Context, protocol.DiagnosticProfileChunk) error
	ReportProfileResult(context.Context, protocol.DiagnosticProfileResult) error
}

// Worker collects requested profiles one at a time. A command is acknowledged
// as accepted only when its collection starts, so the Server's record moves to
// "collecting" with an accurate start time and queued commands stay pending.
type Worker struct {
	agentID string
	api     API
	logger  agentlogging.Logger
	queue   chan protocol.Command
	mu      sync.Mutex
	seen    map[string]time.Time
	now     func() time.Time
}

// NewWorker returns a worker for the Agent agentID.
func NewWorker(agentID string, api API, logger agentlogging.Logger) *Worker {
	return &Worker{
		agentID: agentID, api: api, logger: logger,
		queue: make(chan protocol.Command, queueSize), seen: make(map[string]time.Time), now: time.Now,
	}
}

// Submit queues a profile command. A command already queued, running or
// recently handled is ignored and reported as submitted; false means the queue
// is full and the command should be rejected.
func (w *Worker) Submit(command protocol.Command) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	for id, at := range w.seen {
		if now.Sub(at) > seenRetention {
			delete(w.seen, id)
		}
	}
	if _, exists := w.seen[command.ID]; exists {
		return true
	}
	select {
	case w.queue <- command:
		w.seen[command.ID] = now
		return true
	default:
		return false
	}
}

// Run processes queued commands until ctx is done.
func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case command := <-w.queue:
			w.process(ctx, command)
		}
	}
}

func (w *Worker) process(ctx context.Context, command protocol.Command) {
	ackCtx, cancel := context.WithTimeout(ctx, callTimeout)
	err := w.api.AckCommand(ackCtx, protocol.CommandAckRequest{
		AgentID: w.agentID, CommandID: command.ID, Status: protocol.CommandStatusAccepted, Message: "profile collection started",
	})
	cancel()
	if err != nil {
		// The Server refuses the start when the request expired or was deleted.
		w.logger.Warn("profile collection not started", "commandId", command.ID, "error", err)
		return
	}
	var buffer limitedBuffer
	if err := CollectBundle(ctx, command.ProfileTypes, command.Seconds, &buffer); err != nil {
		w.logger.Warn("profile collection failed", "commandId", command.ID, "profileTypes", command.ProfileTypes, "error", err)
		w.reportFailure(command.ID, err.Error())
		return
	}
	if err := w.upload(ctx, command.ID, buffer.Bytes()); err != nil {
		w.logger.Warn("profile upload failed", "commandId", command.ID, "error", err)
		w.reportFailure(command.ID, "profile upload failed: "+err.Error())
		return
	}
	w.logger.Info("profile collected", "commandId", command.ID, "profileTypes", command.ProfileTypes, "bytes", buffer.Len())
}

func (w *Worker) upload(ctx context.Context, id string, data []byte) error {
	for seq, offset := 0, 0; offset < len(data); seq, offset = seq+1, offset+ChunkBytes {
		end := min(offset+ChunkBytes, len(data))
		callCtx, cancel := context.WithTimeout(ctx, callTimeout)
		err := w.api.UploadProfileChunk(callCtx, protocol.DiagnosticProfileChunk{
			ID: id, Seq: seq, Data: base64.StdEncoding.EncodeToString(data[offset:end]),
		})
		cancel()
		if err != nil {
			return err
		}
	}
	sum := sha256.Sum256(data)
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return w.api.ReportProfileResult(callCtx, protocol.DiagnosticProfileResult{
		ID: id, Status: protocol.CommandStatusCompleted, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
	})
}

// reportFailure tells the Server why a collection failed; it also runs while
// the Agent stops, so it uses its own short timeout.
func (w *Worker) reportFailure(id, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
	defer cancel()
	if len(message) > maxErrorBytes {
		message = strings.ToValidUTF8(message[:maxErrorBytes], "")
	}
	if err := w.api.ReportProfileResult(ctx, protocol.DiagnosticProfileResult{
		ID: id, Status: protocol.CommandStatusFailed, Error: message,
	}); err != nil {
		w.logger.Warn("profile failure report failed", "commandId", id, "error", err)
	}
}
