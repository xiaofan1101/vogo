package agentmanager

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/diagnostics"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// newProfileTenant 建一个测试租户，结束时删掉它的诊断采集和分片。
func newProfileTenant(t *testing.T) string {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.diagnostic_capture_chunk WHERE tenant_id=$1",
			"DELETE FROM shared.diagnostic_capture WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup diagnostics fixture: %v", err)
			}
		}
	})
	return tenantID
}

func createProfileRecord(t *testing.T, tenantID string, status diagnostics.Status, createdAt time.Time) diagnostics.Record {
	t.Helper()
	record := diagnostics.Record{
		ID: strconv.FormatInt(snowflake.GenID(), 10), TenantID: tenantID, TargetType: diagnostics.TargetAgent, TargetID: "77",
		TargetName: "agent-a", ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap}, Status: status, CreatedAt: createdAt,
		Deadline: diagnostics.DeadlineFor(createdAt, []diagnostics.ProfileType{diagnostics.ProfileHeap}, 0),
	}
	if err := diagnostics.DefaultStore.Create(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestProfileResultFailsTheRecordWhenTheUploadIsNotTheSelectedBundlePostgres(t *testing.T) {
	acme := newProfileTenant(t)
	owner := profileIdentity(acme, 77)
	record := createProfileRecord(t, acme, diagnostics.StatusCollecting, time.Now())
	data := []byte("not a zip")
	if err := profileChunk(context.Background(), owner, agentmodel.ProfileChunk{Id: profileCommandID(record.ID), Data: base64.StdEncoding.EncodeToString(data)}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	err := profileResult(context.Background(), owner, agentmodel.ProfileResult{Id: profileCommandID(record.ID), Status: "completed", Size: int64(len(data)), Sha256: hex.EncodeToString(sum[:])})
	if errorKey(err) != "agent.profile_bundle_invalid" {
		t.Fatalf("invalid bundle error = %v, want agent.profile_bundle_invalid", err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, record.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_invalid_bundle" {
		t.Fatalf("record = %+v, want failed because the bundle is invalid", current)
	}
}

func TestProfileUploadOnlyAcceptsCollectionsAddressedToTheAgentPostgres(t *testing.T) {
	acme := newProfileTenant(t)
	record := createProfileRecord(t, acme, diagnostics.StatusCollecting, time.Now())
	bundle := heapBundle(t)
	chunk := agentmodel.ProfileChunk{Id: profileCommandID(record.ID), Seq: 0, Data: base64.StdEncoding.EncodeToString(bundle)}

	for name, identity := range map[string]agentmodel.Identity{
		"another agent of the tenant":         profileIdentity(acme, 78),
		"the same agent id in another tenant": profileIdentity(newProfileTenant(t), 77),
	} {
		if err := profileChunk(context.Background(), identity, chunk); errorKey(err) != "agent.profile_not_found" {
			t.Fatalf("%s: chunk error = %v, want agent.profile_not_found", name, err)
		}
		if err := profileResult(context.Background(), identity, agentmodel.ProfileResult{Id: chunk.Id, Status: "failed", Error: "x"}); errorKey(err) != "agent.profile_not_found" {
			t.Fatalf("%s: result error = %v, want agent.profile_not_found", name, err)
		}
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, record.ID); current.Status != diagnostics.StatusCollecting {
		t.Fatalf("status after foreign messages = %s, want collecting", current.Status)
	}

	owner := profileIdentity(acme, 77)
	if err := profileChunk(context.Background(), owner, agentmodel.ProfileChunk{Id: chunk.Id, Data: "not base64!"}); errorKey(err) != "agent.profile_chunk_invalid" {
		t.Fatalf("invalid chunk error = %v, want agent.profile_chunk_invalid", err)
	}
	if err := profileChunk(context.Background(), owner, agentmodel.ProfileChunk{Id: "job:1", Data: chunk.Data}); errorKey(err) != "agent.profile_not_found" {
		t.Fatalf("non-profile id error = %v, want agent.profile_not_found", err)
	}
	if err := profileChunk(context.Background(), owner, chunk); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bundle)
	if err := profileResult(context.Background(), owner, agentmodel.ProfileResult{Id: chunk.Id, Status: "completed", Size: int64(len(bundle)), Sha256: hex.EncodeToString(sum[:])}); err != nil {
		t.Fatal(err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, record.ID); current.Status != diagnostics.StatusDone || current.Size != int64(len(bundle)) {
		t.Fatalf("record = %+v, want done with the bundle size", current)
	}
}

func TestProfileResultFailsTheRecordOnAChecksumMismatchOrAgentFailurePostgres(t *testing.T) {
	acme := newProfileTenant(t)
	owner := profileIdentity(acme, 77)

	mismatch := createProfileRecord(t, acme, diagnostics.StatusCollecting, time.Now())
	if err := profileChunk(context.Background(), owner, agentmodel.ProfileChunk{Id: profileCommandID(mismatch.ID), Data: base64.StdEncoding.EncodeToString([]byte("abc"))}); err != nil {
		t.Fatal(err)
	}
	err := profileResult(context.Background(), owner, agentmodel.ProfileResult{Id: profileCommandID(mismatch.ID), Status: "completed", Size: 3, Sha256: hex.EncodeToString(make([]byte, 32))})
	if errorKey(err) != "agent.profile_checksum_mismatch" {
		t.Fatalf("mismatch error = %v, want agent.profile_checksum_mismatch", err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, mismatch.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_checksum" {
		t.Fatalf("record = %+v, want failed with the checksum reason", current)
	}

	failed := createProfileRecord(t, acme, diagnostics.StatusCollecting, time.Now())
	if err := profileResult(context.Background(), owner, agentmodel.ProfileResult{Id: profileCommandID(failed.ID), Status: "failed", Error: "cpu profiling already in use"}); err != nil {
		t.Fatal(err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, failed.ID); current.ErrorKey != "diagnostics.error_agent_failed" || current.ErrorText != "cpu profiling already in use" {
		t.Fatalf("record = %+v, want the agent's failure reason", current)
	}
	if err := profileResult(context.Background(), owner, agentmodel.ProfileResult{Id: profileCommandID(failed.ID), Status: "done"}); errorKey(err) != "agent.profile_result_invalid" {
		t.Fatalf("unknown status error = %v, want agent.profile_result_invalid", err)
	}
}

func TestProfileAckStartsOnlyPendingCollectionsForTheAgentPostgres(t *testing.T) {
	ctx := context.Background()
	acme := newProfileTenant(t)
	owner := profileIdentity(acme, 77)
	ack := func(identity agentmodel.Identity, id, status string) error {
		return profileAck(ctx, identity, id, agentmodel.TaskCommandAckRequest{
			AgentId: identity.AgentId, CommandId: profileCommandID(id), Status: status, Message: "queue is full",
		})
	}

	record := createProfileRecord(t, acme, diagnostics.StatusPending, time.Now())
	request := diagnostics.RequestFor(record)
	if err := diagnostics.Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = diagnostics.Withdraw(ctx, request) })

	if err := ack(profileIdentity(acme, 78), record.ID, "accepted"); errorKey(err) != "agent.profile_not_found" {
		t.Fatalf("another agent's ack error = %v, want agent.profile_not_found", err)
	}
	if err := profileAck(ctx, owner, record.ID, agentmodel.TaskCommandAckRequest{AgentId: "agent-b", CommandId: profileCommandID(record.ID), Status: "accepted"}); errorKey(err) != "agent.credential_agent_id_mismatch" {
		t.Fatalf("mismatched agent id error = %v, want agent.credential_agent_id_mismatch", err)
	}
	if err := ack(owner, record.ID, "accepted"); err != nil {
		t.Fatal(err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, record.ID); current.Status != diagnostics.StatusCollecting || current.StartedAt == nil {
		t.Fatalf("record = %+v, want collecting with a start time", current)
	}
	if err := ack(owner, record.ID, "accepted"); err != nil {
		t.Fatalf("a repeated start acknowledgement must succeed, got %v", err)
	}

	expired := createProfileRecord(t, acme, diagnostics.StatusPending, time.Now().Add(-time.Hour))
	if err := ack(owner, expired.ID, "accepted"); errorKey(err) != "agent.profile_not_pending" {
		t.Fatalf("expired ack error = %v, want agent.profile_not_pending", err)
	}

	rejected := createProfileRecord(t, acme, diagnostics.StatusPending, time.Now())
	if err := ack(owner, rejected.ID, "failed"); err != nil {
		t.Fatal(err)
	}
	if current, _ := diagnostics.DefaultStore.Load(context.Background(), acme, rejected.ID); current.Status != diagnostics.StatusFailed || current.ErrorKey != "diagnostics.error_agent_rejected" {
		t.Fatalf("record = %+v, want failed because the agent refused", current)
	}
}
