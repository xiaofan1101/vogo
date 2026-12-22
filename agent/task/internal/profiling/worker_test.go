package profiling

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

type fakeAPI struct {
	mu      sync.Mutex
	ackErr  error
	acks    []protocol.CommandAckRequest
	chunks  []protocol.DiagnosticProfileChunk
	results []protocol.DiagnosticProfileResult
}

func (f *fakeAPI) AckCommand(_ context.Context, request protocol.CommandAckRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks = append(f.acks, request)
	return f.ackErr
}

func (f *fakeAPI) UploadProfileChunk(_ context.Context, chunk protocol.DiagnosticProfileChunk) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chunks = append(f.chunks, chunk)
	return nil
}

func (f *fakeAPI) ReportProfileResult(_ context.Context, result protocol.DiagnosticProfileResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = append(f.results, result)
	return nil
}

type discardLogger struct{}

func (discardLogger) Debug(string, ...any) {}
func (discardLogger) Info(string, ...any)  {}
func (discardLogger) Warn(string, ...any)  {}
func (discardLogger) Error(string, ...any) {}

func TestSubmitIgnoresResentCommandsAndRejectsWhenTheQueueIsFull(t *testing.T) {
	worker := NewWorker("agent-a", &fakeAPI{}, discardLogger{})
	if !worker.Submit(protocol.Command{ID: "profile:1"}) || !worker.Submit(protocol.Command{ID: "profile:1"}) {
		t.Fatal("a resent command must be accepted without queueing it twice")
	}
	if len(worker.queue) != 1 {
		t.Fatalf("queued commands = %d, want 1", len(worker.queue))
	}
	for index := 2; index <= queueSize; index++ {
		if !worker.Submit(protocol.Command{ID: "profile:" + string(rune('0'+index))}) {
			t.Fatalf("command %d must fit in the queue", index)
		}
	}
	if worker.Submit(protocol.Command{ID: "profile:overflow"}) {
		t.Fatal("a full queue must reject further commands")
	}

	// 处理过的编号保留一段时间后才忘掉。
	now := time.Now()
	worker.now = func() time.Time { return now.Add(seenRetention + time.Minute) }
	<-worker.queue
	if !worker.Submit(protocol.Command{ID: "profile:1"}) || len(worker.queue) != queueSize {
		t.Fatalf("an expired id may be queued again, queue = %d", len(worker.queue))
	}
}

func TestProcessAcknowledgesUploadsChunksAndReportsTheDigest(t *testing.T) {
	api := &fakeAPI{}
	worker := NewWorker("agent-a", api, discardLogger{})
	worker.process(context.Background(), protocol.Command{ID: "profile:7", ProfileTypes: []string{TypeHeap, TypeGoroutine}})

	if len(api.acks) != 1 || api.acks[0].Status != protocol.CommandStatusAccepted || api.acks[0].AgentID != "agent-a" {
		t.Fatalf("acks = %+v, want one accepted acknowledgement", api.acks)
	}
	var data bytes.Buffer
	for seq, chunk := range api.chunks {
		if chunk.ID != "profile:7" || chunk.Seq != seq {
			t.Fatalf("chunk %d = %+v, want sequential chunks of profile:7", seq, chunk)
		}
		raw, err := base64.StdEncoding.DecodeString(chunk.Data)
		if err != nil || len(raw) > ChunkBytes {
			t.Fatalf("chunk %d is not base64 within the chunk size: %v", seq, err)
		}
		data.Write(raw)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatalf("uploaded data is not a zip: %v", err)
	}
	var names []string
	for _, entry := range archive.File {
		names = append(names, entry.Name)
	}
	if strings.Join(names, ",") != "heap.pb.gz,goroutine.pb.gz" {
		t.Fatalf("zip entries = %v, want heap and goroutine profiles", names)
	}
	sum := sha256.Sum256(data.Bytes())
	if len(api.results) != 1 || api.results[0].Status != protocol.CommandStatusCompleted ||
		api.results[0].Size != int64(data.Len()) || api.results[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("results = %+v, want completed with size %d and the digest", api.results, data.Len())
	}
}

func TestProcessStopsWhenTheServerRefusesTheStart(t *testing.T) {
	api := &fakeAPI{ackErr: errors.New("expired")}
	worker := NewWorker("agent-a", api, discardLogger{})
	worker.process(context.Background(), protocol.Command{ID: "profile:8", ProfileTypes: []string{TypeHeap}})
	if len(api.chunks) != 0 || len(api.results) != 0 {
		t.Fatalf("a refused collection must not upload anything: chunks=%d results=%d", len(api.chunks), len(api.results))
	}
}

func TestProcessReportsACanceledCollection(t *testing.T) {
	api := &fakeAPI{}
	worker := NewWorker("agent-a", api, discardLogger{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	worker.process(ctx, protocol.Command{ID: "profile:9", ProfileTypes: []string{TypeCPU, TypeHeap}, Seconds: 30})
	if len(api.results) != 1 || api.results[0].Status != protocol.CommandStatusFailed || api.results[0].Error != ErrCanceled.Error() {
		t.Fatalf("results = %+v, want one failure with the cancel reason", api.results)
	}
}

func TestValidateRequest(t *testing.T) {
	for _, test := range []struct {
		types   []string
		seconds int
		valid   bool
	}{
		{[]string{TypeCPU}, 30, true},
		{[]string{TypeCPU, TypeMutex, TypeBlock, TypeHeap, TypeGoroutine}, MinSeconds, true},
		{[]string{TypeHeap, TypeGoroutine}, 0, true},
		{[]string{TypeCPU, TypeHeap}, 0, false},
		{[]string{TypeBlock}, MaxSeconds + 1, false},
		{[]string{TypeHeap}, 30, false},
		{[]string{"trace"}, 30, false},
		{[]string{TypeHeap, TypeHeap}, 0, false},
		{nil, 0, false},
	} {
		if err := ValidateRequest(test.types, test.seconds); (err == nil) != test.valid {
			t.Fatalf("ValidateRequest(%v, %d) = %v, want valid=%t", test.types, test.seconds, err, test.valid)
		}
	}
}

func TestCollectBundleSharesOneWindowForTimedProfiles(t *testing.T) {
	var buffer bytes.Buffer
	started := time.Now()
	if err := CollectBundle(context.Background(), []string{TypeCPU, TypeMutex, TypeBlock}, MinSeconds, &buffer); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > MinSeconds*time.Second+3*time.Second {
		t.Fatalf("three timed profiles took %s, want one shared window", elapsed)
	}
	archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil || len(archive.File) != 3 {
		t.Fatalf("bundle = %v entries, %v; want cpu, mutex and block", len(archive.File), err)
	}
}
