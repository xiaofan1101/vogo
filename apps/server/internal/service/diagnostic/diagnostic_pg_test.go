package diagnostic

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/diagnostics"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 租户看不到、也采不了 Server 实例；Agent 中心的性能诊断看不到 Server 实例的采集。
func TestTenantsCannotSeeOrTargetServerInstancesPostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := pgtest.NewTenant(t)
	heap := []diagnostics.ProfileType{diagnostics.ProfileHeap}
	createServerCapture := func(owner string) string {
		t.Helper()
		now := time.Now()
		id := strconv.FormatInt(snowflake.GenID(), 10)
		t.Cleanup(func() {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.diagnostic_capture WHERE id=$1", id); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		})
		if err := diagnostics.DefaultStore.Create(ctx, diagnostics.Record{
			ID: id, TenantID: owner, TargetType: diagnostics.TargetServer, TargetID: "0", ProfileTypes: heap,
			Status: diagnostics.StatusDone, CreatedAt: now, Deadline: diagnostics.DeadlineFor(now, heap, 0),
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	platformCapture := createServerCapture(consts.DefaultTenantId)
	tenantCapture := createServerCapture(tenantID)

	if _, err := loadRecord(ctx, tenantID, diagnostics.TargetServer, tenantCapture); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("tenant loading a server profile error = %v, want diagnostics.not_found", err)
	}
	if _, err := loadRecord(ctx, tenantID, diagnostics.TargetServer, platformCapture); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("a tenant must not read the platform's capture, err = %v", err)
	}
	if _, err := loadRecord(ctx, consts.DefaultTenantId, diagnostics.TargetServer, platformCapture); err != nil {
		t.Fatalf("platform loading a server profile: %v", err)
	}
	if _, err := loadRecord(ctx, consts.DefaultTenantId, diagnostics.TargetAgent, platformCapture); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("agent page loading a server profile error = %v, want diagnostics.not_found", err)
	}
	if _, err := requireAccess(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID}), diagnostics.TargetServer); errorKey(err) != "diagnostics.server_platform_only" {
		t.Fatalf("tenant server access error = %v, want diagnostics.server_platform_only", err)
	}
	if _, err := findTarget(ctx, tenantID, diagnostics.TargetServer, "0"); errorKey(err) != "diagnostics.target_not_found" {
		t.Fatalf("tenant targeting a server error = %v, want diagnostics.target_not_found", err)
	}
	if _, err := loadRecord(ctx, tenantID, diagnostics.TargetAgent, "../42"); errorKey(err) != "diagnostics.not_found" {
		t.Fatalf("malformed id error = %v, want diagnostics.not_found", err)
	}
}
