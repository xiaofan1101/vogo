package control

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
)

const waitLimit = 2 * time.Second

type fakeAPI struct {
	commands chan protocol.Command
	acks     chan protocol.CommandAckRequest
	// blockAcks 不为 nil 时应答一直等到它关闭或 ctx 结束，模拟应答很慢。
	blockAcks chan struct{}
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		commands: make(chan protocol.Command, protocol.MaxControlCommands),
		acks:     make(chan protocol.CommandAckRequest, protocol.MaxControlCommands),
	}
}

func (f *fakeAPI) Commands() <-chan protocol.Command { return f.commands }

func (f *fakeAPI) AckCommand(ctx context.Context, request protocol.CommandAckRequest) error {
	if f.blockAcks != nil {
		select {
		case <-f.blockAcks:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.acks <- request
	return nil
}

func (*fakeAPI) UploadProfileChunk(context.Context, protocol.DiagnosticProfileChunk) error {
	return nil
}
func (*fakeAPI) ReportProfileResult(context.Context, protocol.DiagnosticProfileResult) error {
	return nil
}

func run(t *testing.T, dispatcher *Dispatcher) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); dispatcher.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitLimit):
			t.Error("dispatcher did not stop with its context")
		}
	})
}

func nextAck(t *testing.T, api *fakeAPI) protocol.CommandAckRequest {
	t.Helper()
	select {
	case ack := <-api.acks:
		return ack
	case <-time.After(waitLimit):
		t.Fatal("the command was not acknowledged")
		return protocol.CommandAckRequest{}
	}
}

func TestCommandIsHandledAndAcknowledgedWithTheHandlerResult(t *testing.T) {
	api := newFakeAPI()
	run(t, NewDispatcher("agent-a", api, func(command protocol.Command) (string, string) {
		return protocol.CommandStatusCompleted, "handled " + command.Type
	}, logging.Default()))

	api.commands <- protocol.Command{ID: "drain:1", Type: protocol.CommandDrain}

	want := protocol.CommandAckRequest{AgentID: "agent-a", CommandID: "drain:1", Status: protocol.CommandStatusCompleted, Message: "handled drain"}
	if ack := nextAck(t, api); ack != want {
		t.Fatalf("ack=%#v want=%#v", ack, want)
	}
}

func TestInvalidCommandIsRejectedWithoutReachingTheHandler(t *testing.T) {
	api := newFakeAPI()
	var handled atomic.Int32
	run(t, NewDispatcher("agent-a", api, func(protocol.Command) (string, string) {
		handled.Add(1)
		return protocol.CommandStatusCompleted, ""
	}, logging.Default()))

	api.commands <- protocol.Command{ID: "command-a", ValidationError: "wire payload is invalid"}

	ack := nextAck(t, api)
	if ack.CommandID != "command-a" || ack.Status != protocol.CommandStatusFailed || strings.Contains(ack.Message, "wire payload") {
		t.Fatalf("invalid control did not produce a sanitized failed ACK: %#v", ack)
	}
	if handled.Load() != 0 {
		t.Fatal("an invalid command reached the Agent's handler")
	}
}

func TestCommandBurstIsAppliedWithoutWaitingForAcknowledgementRPC(t *testing.T) {
	api := newFakeAPI()
	api.blockAcks = make(chan struct{})
	var handled atomic.Int32
	dispatcher := NewDispatcher("agent-a", api, func(protocol.Command) (string, string) {
		handled.Add(1)
		return protocol.CommandStatusCompleted, ""
	}, logging.Default())
	for index := range protocol.MaxControlCommands {
		api.commands <- protocol.Command{ID: fmt.Sprintf("drain:%d", index), Type: protocol.CommandDrain}
	}

	run(t, dispatcher)

	deadline := time.Now().Add(waitLimit)
	for handled.Load() < protocol.MaxControlCommands && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if handled.Load() != protocol.MaxControlCommands {
		t.Fatalf("a slow acknowledgement blocked the burst: handled=%d", handled.Load())
	}
	if pending := dispatcher.PendingAcks(); pending < protocol.MaxControlCommands-1 {
		t.Fatalf("acknowledgements were dropped: pending=%d", pending)
	}
	close(api.blockAcks)
	for range protocol.MaxControlCommands {
		nextAck(t, api)
	}
}

func TestProfileCommandsAreRejectedOnlyWhenTheQueueIsFull(t *testing.T) {
	dispatcher := NewDispatcher("agent-a", newFakeAPI(), func(protocol.Command) (string, string) {
		t.Error("a profile command reached the Agent's handler")
		return protocol.CommandStatusFailed, ""
	}, logging.Default())
	// 采集器没有运行，命令只排队；排满之后的才会被拒绝。
	for index := 0; ; index++ {
		status, message, answered := dispatcher.apply(protocol.Command{
			ID: fmt.Sprintf("profile:%d", index), Type: protocol.CommandProfile, ProfileTypes: []string{"heap"},
		})
		if answered {
			continue
		}
		if index == 0 {
			t.Fatal("the first profile command was rejected")
		}
		if status != protocol.CommandStatusFailed || message != "profile queue is full" {
			t.Fatalf("full queue: status=%q message=%q", status, message)
		}
		return
	}
}
