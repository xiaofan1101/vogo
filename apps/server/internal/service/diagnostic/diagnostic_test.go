package diagnostic

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/infra/diagnostics"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func useTempStore(t *testing.T) *diagnostics.Store {
	t.Helper()
	root := t.TempDir()
	previous := diagnostics.DefaultStore
	diagnostics.DefaultStore = diagnostics.NewStore(func() string { return root })
	t.Cleanup(func() { diagnostics.DefaultStore = previous })
	return diagnostics.DefaultStore
}

func errorKey(err error) string {
	return gerror.Code(err).Message()
}

func TestTenantsCannotSeeOrTargetServerInstances(t *testing.T) {
	store := useTempStore(t)
	now := time.Now()
	for _, tenantID := range []string{"acme", consts.DefaultTenantId} {
		heap := []diagnostics.ProfileType{diagnostics.ProfileHeap}
		record := diagnostics.Record{
			ID: "42", TenantID: tenantID, TargetType: diagnostics.TargetServer, TargetID: "0", ProfileTypes: heap,
			Status: diagnostics.StatusDone, CreatedAt: now, Deadline: diagnostics.DeadlineFor(now, heap, 0),
		}
		if err := store.Create(record); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loadRecord("acme", diagnostics.TargetServer, "42"); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("tenant loading a server profile error = %v, want diagnostics.not_found", err)
	}
	if _, err := loadRecord(consts.DefaultTenantId, diagnostics.TargetServer, "42"); err != nil {
		t.Fatalf("platform loading a server profile: %v", err)
	}
	// Agent 中心的性能诊断看不到 Server 实例的采集。
	if _, err := loadRecord(consts.DefaultTenantId, diagnostics.TargetAgent, "42"); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("agent page loading a server profile error = %v, want diagnostics.not_found", err)
	}
	if _, err := requireAccess(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "acme"}), diagnostics.TargetServer); errorKey(err) != "diagnostics.server_platform_only" {
		t.Fatalf("tenant server access error = %v, want diagnostics.server_platform_only", err)
	}
	if _, err := findTarget(context.Background(), "acme", diagnostics.TargetServer, "0"); errorKey(err) != "diagnostics.target_not_found" {
		t.Fatalf("tenant targeting a server error = %v, want diagnostics.target_not_found", err)
	}
	if _, err := loadRecord("acme", diagnostics.TargetAgent, "../42"); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("malformed id error = %v, want diagnostics.not_found", err)
	}
}

func TestNormalizeRequestSharesOneDurationAcrossTimedProfiles(t *testing.T) {
	cpu, heap, mutex := diagnostics.ProfileCPU, diagnostics.ProfileHeap, diagnostics.ProfileMutex
	for _, test := range []struct {
		types   []diagnostics.ProfileType
		seconds int
		want    int
		key     string
	}{
		{[]diagnostics.ProfileType{cpu, heap}, 0, diagnostics.DefaultSeconds, ""},
		{[]diagnostics.ProfileType{mutex, cpu}, 5, 5, ""},
		{[]diagnostics.ProfileType{diagnostics.ProfileBlock}, 121, 0, "diagnostics.seconds_out_of_range"},
		{[]diagnostics.ProfileType{cpu}, 4, 0, "diagnostics.seconds_out_of_range"},
		{[]diagnostics.ProfileType{heap, diagnostics.ProfileGoroutine}, 60, 0, ""},
		{[]diagnostics.ProfileType{"trace"}, 30, 0, "diagnostics.profile_type_invalid"},
		{nil, 30, 0, "diagnostics.profile_type_invalid"},
	} {
		_, got, err := normalizeRequest(test.types, test.seconds)
		if got != test.want || (test.key == "" && err != nil) || (test.key != "" && errorKey(err) != test.key) {
			t.Fatalf("normalizeRequest(%v, %d) = %d, %v; want %d, %q", test.types, test.seconds, got, err, test.want, test.key)
		}
	}
}

// insertAgent 在平台租户插入一台任务 Agent。
func insertAgent(ctx context.Context, tx gdb.TX, status string) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.AgentNode.Ctx(ctx).TX(tx).Data(do.AgentNode{
		Id: id, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: snowflake.GenID(), MachineId: fmt.Sprintf("m-%d", id),
		AgentType: agentmodel.AgentTypeTask, AgentId: fmt.Sprintf("diag-%d", id), Name: fmt.Sprintf("diag-%d", id),
		TokenId: fmt.Sprintf("t-%d", id), SecretHash: fmt.Sprintf("%064d", 0), Status: status,
	}).Insert()
	return id, err
}

func TestCollectRequiresTheAllDataScope(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		useTempStore(t)
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 4, []string{"monitor:diagnostic:collect", "monitor:diagnostic:list"}); err != nil {
			return err
		}
		_, err := Collect(ctx, CollectInput{TargetType: diagnostics.TargetServer, TargetID: "0", ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap}})
		if code := gerror.Code(err).Code(); code != consts.CodeNoPermission || errorKey(err) != "diagnostics.all_data_scope_required" {
			t.Fatalf("collect with self scope error = %v (code %d), want all_data_scope_required", err, code)
		}
		if _, err := List(ctx, diagnostics.TargetAgent); errorKey(err) != "diagnostics.all_data_scope_required" {
			t.Fatalf("list with self scope error = %v, want all_data_scope_required", err)
		}
		return nil
	})
}

func TestAgentTargetsStayWithinTheirTenant(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		online, err := insertAgent(ctx, tx, "online")
		if err != nil {
			return err
		}
		revoked, err := insertAgent(ctx, tx, "revoked")
		if err != nil {
			return err
		}
		target, err := findTarget(ctx, consts.DefaultTenantId, diagnostics.TargetAgent, strconv.FormatInt(online, 10))
		if err != nil || !target.Online {
			t.Fatalf("own agent = %+v, %v; want an online target", target, err)
		}
		if _, err := findTarget(ctx, "acme", diagnostics.TargetAgent, strconv.FormatInt(online, 10)); errorKey(err) != "diagnostics.target_not_found" {
			t.Fatalf("another tenant's agent error = %v, want diagnostics.target_not_found", err)
		}
		if _, err := findTarget(ctx, consts.DefaultTenantId, diagnostics.TargetAgent, strconv.FormatInt(revoked, 10)); errorKey(err) != "diagnostics.target_not_found" {
			t.Fatalf("revoked agent error = %v, want diagnostics.target_not_found", err)
		}
		return nil
	})
}

func TestCollectQueuesRequestsUpToTheInFlightLimit(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		store := useTempStore(t)
		online, err := insertAgent(ctx, tx, "online")
		if err != nil {
			return err
		}
		offline, err := insertAgent(ctx, tx, "offline")
		if err != nil {
			return err
		}
		input := CollectInput{TargetType: diagnostics.TargetAgent, TargetID: strconv.FormatInt(online, 10), ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap, diagnostics.ProfileCPU}}
		if _, err := Collect(ctx, CollectInput{TargetType: diagnostics.TargetAgent, TargetID: strconv.FormatInt(offline, 10), ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap}}); errorKey(err) != "diagnostics.target_offline" {
			t.Fatalf("offline agent error = %v, want diagnostics.target_offline", err)
		}
		var ids []string
		t.Cleanup(func() {
			for _, id := range ids {
				if record, err := store.Load(consts.DefaultTenantId, id); err == nil {
					_ = diagnostics.Withdraw(context.Background(), diagnostics.RequestFor(record))
				}
			}
		})
		for range diagnostics.MaxInFlightPerTenant {
			id, err := Collect(ctx, input)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if _, err := Collect(ctx, input); errorKey(err) != "diagnostics.too_many_in_flight" {
			t.Fatalf("collection beyond the limit error = %v, want diagnostics.too_many_in_flight", err)
		}
		record, err := store.Load(consts.DefaultTenantId, ids[0])
		if err != nil {
			return err
		}
		if record.Status != diagnostics.StatusPending || record.Seconds != diagnostics.DefaultSeconds || record.CreatedBy == 0 ||
			len(record.ProfileTypes) != 2 || record.ProfileTypes[0] != diagnostics.ProfileCPU {
			t.Fatalf("record = %+v, want pending cpu+heap with the default duration and the creator", record)
		}
		if items, err := List(ctx, diagnostics.TargetServer); err != nil || len(items) != 0 {
			t.Fatalf("server list = %d items, %v; agent collections must not show up there", len(items), err)
		}
		pending, err := diagnostics.PendingForAgent(ctx, consts.DefaultTenantId, strconv.FormatInt(online, 10), time.Now().Add(3*time.Second))
		if err != nil {
			return err
		}
		if len(pending) != diagnostics.MaxInFlightPerTenant {
			t.Fatalf("queued requests = %d, want %d", len(pending), diagnostics.MaxInFlightPerTenant)
		}

		if err := Delete(ctx, diagnostics.TargetServer, ids[:1]); errorKey(err) != "diagnostics.not_found" {
			t.Fatalf("deleting an agent collection from the server page error = %v, want diagnostics.not_found", err)
		}
		if err := Delete(ctx, diagnostics.TargetAgent, ids[:1]); err != nil {
			return err
		}
		if _, err := store.Load(consts.DefaultTenantId, ids[0]); err == nil {
			t.Fatal("a deleted collection must be gone")
		}
		claimed, err := diagnostics.Claim(ctx, diagnostics.RequestFor(record))
		if err != nil || claimed {
			t.Fatalf("deleted request claim = %v, %v; want withdrawn", claimed, err)
		}
		return nil
	})
}
