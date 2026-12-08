package agentmanager

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/infra/diagnostics"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// useTempDiagnosticStore 让诊断文件写进临时目录，测试结束后恢复。
func useTempDiagnosticStore(t *testing.T) *diagnostics.Store {
	t.Helper()
	root := t.TempDir()
	previous := diagnostics.DefaultStore
	diagnostics.DefaultStore = diagnostics.NewStore(func() string { return root })
	t.Cleanup(func() { diagnostics.DefaultStore = previous })
	return diagnostics.DefaultStore
}

func profileIdentity(tenantID string, agentRecordID int64) agentmodel.Identity {
	return agentmodel.Identity{TenantId: tenantID, AgentRecordId: agentRecordID, AgentId: "agent-a", AgentType: agentmodel.AgentTypeTask}
}

func createProfileRecord(t *testing.T, store *diagnostics.Store, status diagnostics.Status, createdAt time.Time) diagnostics.Record {
	t.Helper()
	record := diagnostics.Record{
		ID: strconv.FormatInt(snowflake.GenID(), 10), TenantID: "acme", TargetType: diagnostics.TargetAgent, TargetID: "77",
		TargetName: "agent-a", ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap}, Status: status, CreatedAt: createdAt,
		Deadline: diagnostics.DeadlineFor(createdAt, []diagnostics.ProfileType{diagnostics.ProfileHeap}, 0),
	}
	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}
	return record
}

// heapBundle 是只含堆内存剖析的 zip，与 Agent 传回的格式相同。
func heapBundle(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	entry, err := archive.Create(diagnostics.ProfileHeap.EntryName())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("heap-profile")); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestProfileResultFailsTheRecordWhenTheUploadIsNotTheSelectedBundle(t *testing.T) {
	store := useTempDiagnosticStore(t)
	owner := profileIdentity("acme", 77)
	record := createProfileRecord(t, store, diagnostics.StatusCollecting, time.Now())
	data := []byte("not a zip")
	if err := profileChunk(owner, agentmodel.ProfileChunk{Id: profileCommandID(record.ID), Data: base64.StdEncoding.EncodeToString(data)}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	err := profileResult(owner, agentmodel.ProfileResult{Id: profileCommandID(record.ID), Status: "completed", Size: int64(len(data)), Sha256: hex.EncodeToString(sum[:])})
	if errorKey(err) != "agent.profile_bundle_invalid" {
		t.Fatalf("invalid bundle error = %v, want agent.profile_bundle_invalid", err)
	}
	if current, _ := store.Load("acme", record.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_invalid_bundle" {
		t.Fatalf("record = %+v, want failed because the bundle is invalid", current)
	}
}

func TestProfileCommandsCarryEverySelectedType(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	request := diagnostics.Request{
		TenantID: "acme", TargetType: diagnostics.TargetAgent, TargetID: "79", ID: strconv.FormatInt(snowflake.GenID(), 10),
		ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileCPU, diagnostics.ProfileGoroutine}, Seconds: 15,
		Deadline: time.Now().Add(time.Minute),
	}
	if err := diagnostics.Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = diagnostics.Withdraw(ctx, request) })
	// 网关缓存最多 2 秒：第一次没读到刚登记的请求时，等缓存过期再读一次。
	commands := profileCommands(ctx, profileIdentity("acme", 79))
	if len(commands) == 0 {
		time.Sleep(2100 * time.Millisecond)
		commands = profileCommands(ctx, profileIdentity("acme", 79))
	}
	if len(commands) != 1 {
		t.Fatalf("commands = %+v, want the one request for agent 79", commands)
	}
	command, ok := commands[0].Payload.(agentmodel.TaskCommand)
	if !ok || command.Type != "profile" || command.Seconds != 15 || len(command.ProfileTypes) != 2 ||
		command.ProfileTypes[0] != "cpu" || command.ProfileTypes[1] != "goroutine" {
		t.Fatalf("command = %+v, want cpu and goroutine for 15 seconds", commands[0].Payload)
	}
}

func errorKey(err error) string {
	return gerror.Code(err).Message()
}

func TestProfileUploadOnlyAcceptsCollectionsAddressedToTheAgent(t *testing.T) {
	store := useTempDiagnosticStore(t)
	record := createProfileRecord(t, store, diagnostics.StatusCollecting, time.Now())
	bundle := heapBundle(t)
	chunk := agentmodel.ProfileChunk{Id: profileCommandID(record.ID), Seq: 0, Data: base64.StdEncoding.EncodeToString(bundle)}

	for name, identity := range map[string]agentmodel.Identity{
		"another agent of the tenant":         profileIdentity("acme", 78),
		"the same agent id in another tenant": profileIdentity("globex", 77),
	} {
		if err := profileChunk(identity, chunk); errorKey(err) != "agent.profile_not_found" {
			t.Fatalf("%s: chunk error = %v, want agent.profile_not_found", name, err)
		}
		if err := profileResult(identity, agentmodel.ProfileResult{Id: chunk.Id, Status: "failed", Error: "x"}); errorKey(err) != "agent.profile_not_found" {
			t.Fatalf("%s: result error = %v, want agent.profile_not_found", name, err)
		}
	}
	if current, _ := store.Load("acme", record.ID); current.Status != diagnostics.StatusCollecting {
		t.Fatalf("status after foreign messages = %s, want collecting", current.Status)
	}

	owner := profileIdentity("acme", 77)
	if err := profileChunk(owner, agentmodel.ProfileChunk{Id: chunk.Id, Data: "not base64!"}); errorKey(err) != "agent.profile_chunk_invalid" {
		t.Fatalf("invalid chunk error = %v, want agent.profile_chunk_invalid", err)
	}
	if err := profileChunk(owner, agentmodel.ProfileChunk{Id: "job:1", Data: chunk.Data}); errorKey(err) != "agent.profile_not_found" {
		t.Fatalf("non-profile id error = %v, want agent.profile_not_found", err)
	}
	if err := profileChunk(owner, chunk); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bundle)
	if err := profileResult(owner, agentmodel.ProfileResult{Id: chunk.Id, Status: "completed", Size: int64(len(bundle)), Sha256: hex.EncodeToString(sum[:])}); err != nil {
		t.Fatal(err)
	}
	if current, _ := store.Load("acme", record.ID); current.Status != diagnostics.StatusDone || current.Size != int64(len(bundle)) {
		t.Fatalf("record = %+v, want done with the bundle size", current)
	}
}

func TestProfileResultFailsTheRecordOnAChecksumMismatchOrAgentFailure(t *testing.T) {
	store := useTempDiagnosticStore(t)
	owner := profileIdentity("acme", 77)

	mismatch := createProfileRecord(t, store, diagnostics.StatusCollecting, time.Now())
	if err := profileChunk(owner, agentmodel.ProfileChunk{Id: profileCommandID(mismatch.ID), Data: base64.StdEncoding.EncodeToString([]byte("abc"))}); err != nil {
		t.Fatal(err)
	}
	err := profileResult(owner, agentmodel.ProfileResult{Id: profileCommandID(mismatch.ID), Status: "completed", Size: 3, Sha256: hex.EncodeToString(make([]byte, 32))})
	if errorKey(err) != "agent.profile_checksum_mismatch" {
		t.Fatalf("mismatch error = %v, want agent.profile_checksum_mismatch", err)
	}
	if current, _ := store.Load("acme", mismatch.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_checksum" {
		t.Fatalf("record = %+v, want failed with the checksum reason", current)
	}

	failed := createProfileRecord(t, store, diagnostics.StatusCollecting, time.Now())
	if err := profileResult(owner, agentmodel.ProfileResult{Id: profileCommandID(failed.ID), Status: "failed", Error: "cpu profiling already in use"}); err != nil {
		t.Fatal(err)
	}
	if current, _ := store.Load("acme", failed.ID); current.ErrorKey != "diagnostics.error_agent_failed" || current.ErrorText != "cpu profiling already in use" {
		t.Fatalf("record = %+v, want the agent's failure reason", current)
	}
	if err := profileResult(owner, agentmodel.ProfileResult{Id: profileCommandID(failed.ID), Status: "done"}); errorKey(err) != "agent.profile_result_invalid" {
		t.Fatalf("unknown status error = %v, want agent.profile_result_invalid", err)
	}
}

func TestProfileAckStartsOnlyPendingCollectionsForTheAgent(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	store := useTempDiagnosticStore(t)
	owner := profileIdentity("acme", 77)
	ack := func(identity agentmodel.Identity, id, status string) error {
		return profileAck(ctx, identity, id, agentmodel.TaskCommandAckRequest{
			AgentId: identity.AgentId, CommandId: profileCommandID(id), Status: status, Message: "queue is full",
		})
	}

	record := createProfileRecord(t, store, diagnostics.StatusPending, time.Now())
	request := diagnostics.RequestFor(record)
	if err := diagnostics.Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = diagnostics.Withdraw(ctx, request) })

	if err := ack(profileIdentity("acme", 78), record.ID, "accepted"); errorKey(err) != "agent.profile_not_found" {
		t.Fatalf("another agent's ack error = %v, want agent.profile_not_found", err)
	}
	if err := profileAck(ctx, owner, record.ID, agentmodel.TaskCommandAckRequest{AgentId: "agent-b", CommandId: profileCommandID(record.ID), Status: "accepted"}); errorKey(err) != "agent.credential_agent_id_mismatch" {
		t.Fatalf("mismatched agent id error = %v, want agent.credential_agent_id_mismatch", err)
	}
	if err := ack(owner, record.ID, "accepted"); err != nil {
		t.Fatal(err)
	}
	if current, _ := store.Load("acme", record.ID); current.Status != diagnostics.StatusCollecting || current.StartedAt == nil {
		t.Fatalf("record = %+v, want collecting with a start time", current)
	}
	if err := ack(owner, record.ID, "accepted"); err != nil {
		t.Fatalf("a repeated start acknowledgement must succeed, got %v", err)
	}

	expired := createProfileRecord(t, store, diagnostics.StatusPending, time.Now().Add(-time.Hour))
	if err := ack(owner, expired.ID, "accepted"); errorKey(err) != "agent.profile_not_pending" {
		t.Fatalf("expired ack error = %v, want agent.profile_not_pending", err)
	}

	rejected := createProfileRecord(t, store, diagnostics.StatusPending, time.Now())
	if err := ack(owner, rejected.ID, "failed"); err != nil {
		t.Fatal(err)
	}
	if current, _ := store.Load("acme", rejected.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_agent_rejected" {
		t.Fatalf("record = %+v, want failed because the agent refused", current)
	}
}
