package configcenter

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 发布记录清理在自己的短事务里提交，夹具也必须提交；每个临时租户在测试结束时按 tenant_id 删除全部夹具数据。
func requireReleaseRetentionDB(t *testing.T) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
}

func newReleaseRetentionTenant(t *testing.T) tenancy.ScopeInfo {
	t.Helper()
	tenantID := "cfg_ret_" + strconv.FormatInt(utility.GenID(), 10)
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO public.tenant (id, name) VALUES ($1, $2)`, tenantID, "config release retention"); err != nil {
		t.Fatal(err)
	}
	scope, err := tenancy.Service().GetTenantScope(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
			for _, table := range []string{"config_release_message", "config_release", "config_namespace"} {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE tenant_id=$1", tenantID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("cleanup release retention fixtures: %v", err)
		}
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", tenantID); err != nil {
			t.Errorf("cleanup release retention tenant: %v", err)
		}
	})
	return scope
}

func withReleaseRetentionTx(scope tenancy.ScopeInfo, run func(ctx context.Context, tx gdb.TX) error) error {
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: scope.Id})
	return tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, run)
}

// retentionRelease 按版本从旧到新描述一条发布记录；base 是同一命名空间里作为对比基线的记录标签。
type retentionRelease struct {
	label, status, releaseType, base string
}

// retentionNamespace 是一个命名空间的发布历史，current、gray 是当前全量和当前灰度版本的标签。
type retentionNamespace struct {
	id            int64
	releases      []retentionRelease
	current, gray string
	ids           map[string]int64
}

func seedRetentionNamespace(t *testing.T, scope tenancy.ScopeInfo, releases []retentionRelease, current, gray string) retentionNamespace {
	t.Helper()
	ns := retentionNamespace{id: utility.GenID(), releases: releases, current: current, gray: gray, ids: map[string]int64{}}
	for _, release := range releases {
		ns.ids[release.label] = utility.GenID()
	}
	err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
		for index, release := range releases {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO config_release (id, tenant_id, namespace_id, release_key, version, title, checksum, release_type, status, base_release_id)
				VALUES ($1, $2, $3, $4, $5, 'retention', 'checksum', $6, $7, $8)
			`, ns.ids[release.label], scope.Id, ns.id, fmt.Sprintf("%d-%s", ns.ids[release.label], release.label), index+1,
				release.releaseType, release.status, ns.ids[release.base]); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO config_namespace (id, tenant_id, app_id, cluster_id, name, current_release_id, current_gray_release_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, ns.id, scope.Id, utility.GenID(), utility.GenID(), fmt.Sprintf("ns-%d", ns.id), ns.ids[current], ns.ids[gray])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ns
}

func seedRetentionMessage(t *testing.T, scope tenancy.ScopeInfo, namespaceID, releaseID int64, age time.Duration) int64 {
	t.Helper()
	id := utility.GenID()
	err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO config_release_message (id, tenant_id, app_id, environment_id, cluster_id, namespace_id, namespace_name, release_id, created_at)
			VALUES ($1, $2, 0, 0, 0, $3, 'application', $4, NOW() - make_interval(secs => $5))
		`, id, scope.Id, namespaceID, releaseID, age.Seconds())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// remainingReleases 返回命名空间剩余记录的标签到对比基线 ID 的映射。
func (ns retentionNamespace) remainingReleases(t *testing.T, scope tenancy.ScopeInfo) map[string]int64 {
	t.Helper()
	labels := make(map[int64]string, len(ns.ids))
	for label, id := range ns.ids {
		labels[id] = label
	}
	remaining := map[string]int64{}
	err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
		rows, err := tx.GetAll(`SELECT id, COALESCE(base_release_id, 0) AS base FROM config_release WHERE tenant_id=$1 AND namespace_id=$2`, scope.Id, ns.id)
		if err != nil {
			return err
		}
		for _, row := range rows {
			remaining[labels[row["id"].Int64()]] = row["base"].Int64()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return remaining
}

func (ns retentionNamespace) assertRemaining(t *testing.T, scope tenancy.ScopeInfo, want map[string]string) {
	t.Helper()
	got := ns.remainingReleases(t, scope)
	if len(got) != len(want) {
		t.Errorf("namespace %d remaining releases = %v, want labels %v", ns.id, got, want)
	}
	for label, base := range want {
		gotBase, ok := got[label]
		if !ok {
			t.Errorf("namespace %d release %s must be retained", ns.id, label)
			continue
		}
		if gotBase != ns.ids[base] {
			t.Errorf("namespace %d release %s base = %d, want %s (%d)", ns.id, label, gotBase, base, ns.ids[base])
		}
	}
}

func remainingMessageIDs(t *testing.T, scope tenancy.ScopeInfo) map[int64]bool {
	t.Helper()
	ids := map[int64]bool{}
	err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
		rows, err := tx.GetAll(`SELECT id FROM config_release_message WHERE tenant_id=$1`, scope.Id)
		for _, row := range rows {
			ids[row["id"].Int64()] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// assertNoDanglingReleaseReferences 清理不能留下指向已删除发布记录的引用，否则数据完整性巡检会把它们报成孤儿。
func assertNoDanglingReleaseReferences(t *testing.T, scope tenancy.ScopeInfo) {
	t.Helper()
	err := withReleaseRetentionTx(scope, func(ctx context.Context, tx gdb.TX) error {
		for name, query := range map[string]string{
			"config_release.base_release_id": `SELECT COUNT(*) FROM config_release child WHERE child.tenant_id=$1 AND COALESCE(child.base_release_id,0)<>0
				AND NOT EXISTS (SELECT 1 FROM config_release parent WHERE parent.tenant_id=child.tenant_id AND parent.id=child.base_release_id)`,
			"config_release_message.release_id": `SELECT COUNT(*) FROM config_release_message child WHERE child.tenant_id=$1
				AND NOT EXISTS (SELECT 1 FROM config_release parent WHERE parent.tenant_id=child.tenant_id AND parent.id=child.release_id)`,
			"config_namespace.current_release_id": `SELECT COUNT(*) FROM config_namespace child WHERE child.tenant_id=$1 AND COALESCE(child.current_release_id,0)<>0
				AND NOT EXISTS (SELECT 1 FROM config_release parent WHERE parent.tenant_id=child.tenant_id AND parent.id=child.current_release_id)`,
			"config_namespace.current_gray_release_id": `SELECT COUNT(*) FROM config_namespace child WHERE child.tenant_id=$1 AND COALESCE(child.current_gray_release_id,0)<>0
				AND NOT EXISTS (SELECT 1 FROM config_release parent WHERE parent.tenant_id=child.tenant_id AND parent.id=child.current_gray_release_id)`,
		} {
			count, err := tx.GetValue(query, scope.Id)
			if err != nil {
				return err
			}
			if count.Int64() != 0 {
				t.Errorf("release cleanup left %d dangling %s references", count.Int64(), name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func releaseChain(count int) []retentionRelease {
	releases := make([]retentionRelease, 0, count)
	for version := 1; version <= count; version++ {
		base := ""
		if version > 1 {
			base = fmt.Sprintf("v%d", version-1)
		}
		releases = append(releases, retentionRelease{label: fmt.Sprintf("v%d", version), status: "published", releaseType: "normal", base: base})
	}
	return releases
}

// 每个命名空间只保留窗口内的终态记录；当前全量、当前灰度、待审批申请和保留记录的对比基线永远不删，
// 每个命名空间、每个租户各自计数，分批删除跨批也不留下悬空引用。
func TestReleaseRetentionKeepsWindowAndReferencedReleasesPostgres(t *testing.T) {
	requireReleaseRetentionDB(t)
	tenantA, tenantB := newReleaseRetentionTenant(t), newReleaseRetentionTenant(t)
	policy := releaseRetentionPolicy{PublishedPerNamespace: 2, RejectedPerNamespace: 1, BatchSize: 2, TimeBudget: time.Minute}

	// 旧的命名空间先写入，ID 更小：如果按租户而不是按命名空间计数，它的记录会整体排在窗口之外。
	older := seedRetentionNamespace(t, tenantA, releaseChain(4), "v4", "")
	// 当前全量版本 v3 之后的灰度发布把它挤出已发布窗口（v8、v6），驳回的申请单独计数（只保留 v7）。
	busy := seedRetentionNamespace(t, tenantA, []retentionRelease{
		{"v1", "published", "normal", ""},
		{"v2", "published", "normal", "v1"},
		{"v3", "published", "normal", "v2"},
		{"v4", "stopped", "gray", "v3"},
		{"v5", "rejected", "normal", "v3"},
		{"v6", "stopped", "gray", "v3"},
		{"v7", "rejected", "normal", "v3"},
		{"v8", "published", "gray", "v3"},
		{"v9", "pending", "normal", "v3"},
	}, "v3", "v8")
	// 人为把当前全量、当前灰度和待审批申请都排到保留窗口之外，验证它们不论版本多旧都不删。
	pinned := seedRetentionNamespace(t, tenantA, []retentionRelease{
		{"v1", "published", "normal", ""},
		{"v2", "published", "gray", "v1"},
		{"v3", "pending", "normal", "v1"},
		{"v4", "stopped", "gray", "v1"},
		{"v5", "stopped", "gray", "v1"},
		{"v6", "stopped", "gray", "v1"},
	}, "v1", "v2")
	other := seedRetentionNamespace(t, tenantB, releaseChain(4), "v4", "")
	staleMessages := []int64{
		seedRetentionMessage(t, tenantA, busy.id, busy.ids["v1"], time.Minute),
		seedRetentionMessage(t, tenantA, busy.id, busy.ids["v4"], time.Minute),
	}
	liveMessages := []int64{
		seedRetentionMessage(t, tenantA, busy.id, busy.ids["v3"], time.Minute),
		seedRetentionMessage(t, tenantA, busy.id, busy.ids["v8"], time.Minute),
	}

	deleted, drained, err := cleanupTenantReleases(context.Background(), tenantA, policy)
	if err != nil {
		t.Fatal(err)
	}
	// older 删 v1，busy 删 v1、v4、v5，pinned 删 v4，共 5 条；每批 2 条，第三批不满即删完。
	if deleted != 5 || !drained {
		t.Errorf("cleanup deleted %d releases (drained=%v), want 5 and drained", deleted, drained)
	}
	// v2 是保留窗口最旧记录 v3 的对比基线，仍保留；它自己的基线 v1 已删除，基线随之清空。
	older.assertRemaining(t, tenantA, map[string]string{"v2": "", "v3": "v2", "v4": "v3"})
	// v2 只因是当前版本 v3 的对比基线而保留，同样清空指向已删除 v1 的基线。
	busy.assertRemaining(t, tenantA, map[string]string{
		"v2": "", "v3": "v2", "v6": "v3", "v7": "v3", "v8": "v3", "v9": "v3",
	})
	pinned.assertRemaining(t, tenantA, map[string]string{
		"v1": "", "v2": "v1", "v3": "v1", "v5": "v1", "v6": "v1",
	})
	messages := remainingMessageIDs(t, tenantA)
	for _, id := range staleMessages {
		if messages[id] {
			t.Errorf("release message %d points at a deleted release and must be removed with it", id)
		}
	}
	for _, id := range liveMessages {
		if !messages[id] {
			t.Errorf("release message %d points at a retained release and must be kept", id)
		}
	}
	assertNoDanglingReleaseReferences(t, tenantA)

	// 清理租户 A 不影响租户 B；轮到租户 B 时按它自己的记录计数。
	other.assertRemaining(t, tenantB, map[string]string{"v1": "", "v2": "v1", "v3": "v2", "v4": "v3"})
	if _, _, err := cleanupTenantReleases(context.Background(), tenantB, policy); err != nil {
		t.Fatal(err)
	}
	other.assertRemaining(t, tenantB, map[string]string{"v2": "", "v3": "v2", "v4": "v3"})
	assertNoDanglingReleaseReferences(t, tenantB)
}

// 积压超过一批时，按时间预算循环分批删除：预算用尽时只删一批并报告未删完，下一轮继续删到只剩保留窗口。
func TestReleaseRetentionDrainsBacklogInBatchesPostgres(t *testing.T) {
	requireReleaseRetentionDB(t)
	scope := newReleaseRetentionTenant(t)
	policy := defaultReleaseRetentionPolicy()
	const excess = 2*configReleaseCleanupBatchSize + configReleaseCleanupBatchSize/2
	total := configReleaseRetainedPerNamespace + excess
	ns := seedRetentionNamespace(t, scope, releaseChain(total), fmt.Sprintf("v%d", total), "")

	exhausted := policy
	exhausted.TimeBudget = 0
	deleted, drained, err := cleanupTenantReleases(context.Background(), scope, exhausted)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != configReleaseCleanupBatchSize || drained {
		t.Fatalf("an exhausted budget must still run exactly one batch: deleted=%d drained=%v", deleted, drained)
	}

	deleted, drained, err = cleanupTenantReleases(context.Background(), scope, policy)
	if err != nil {
		t.Fatal(err)
	}
	// 保留窗口最旧记录的对比基线也保留，所以剩下保留数 + 1 条。
	if want := int64(excess - 1 - configReleaseCleanupBatchSize); deleted != want || !drained {
		t.Fatalf("the next run must drain the backlog in batches: deleted=%d drained=%v, want %d", deleted, drained, want)
	}
	remaining := ns.remainingReleases(t, scope)
	if len(remaining) != configReleaseRetainedPerNamespace+1 {
		t.Fatalf("remaining releases = %d, want %d", len(remaining), configReleaseRetainedPerNamespace+1)
	}
	oldestKept := fmt.Sprintf("v%d", total-configReleaseRetainedPerNamespace)
	if _, ok := remaining[oldestKept]; !ok {
		t.Fatalf("the base of the oldest retained release %s must be kept", oldestKept)
	}
	if remaining[oldestKept] != 0 {
		t.Fatalf("the kept base %s must no longer point at a deleted release", oldestKept)
	}
	assertNoDanglingReleaseReferences(t, scope)
}

// 长轮询只取每个命名空间最新的通知 ID：超过保留期且已被同一命名空间更新通知取代的消息才删除，
// 每个命名空间最新的一条无论多旧都保留，租户之间互不影响。
func TestReleaseMessageRetentionKeepsNewestPerNamespacePostgres(t *testing.T) {
	requireReleaseRetentionDB(t)
	tenantA, tenantB := newReleaseRetentionTenant(t), newReleaseRetentionTenant(t)
	day := 24 * time.Hour
	busy, idle, quiet, other := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
	release := utility.GenID()
	expired := []int64{
		seedRetentionMessage(t, tenantA, busy, release, 10*day),
		seedRetentionMessage(t, tenantA, busy, release, 9*day),
		seedRetentionMessage(t, tenantA, quiet, release, 10*day),
	}
	kept := []int64{
		seedRetentionMessage(t, tenantA, busy, release, day),
		// 长期没有发布的命名空间只有一条旧通知，删掉后首次订阅（-1）拿不到当前通知 ID。
		seedRetentionMessage(t, tenantA, idle, release, 30*day),
		seedRetentionMessage(t, tenantA, quiet, release, 8*day),
	}
	otherTenant := []int64{
		seedRetentionMessage(t, tenantB, other, release, 10*day),
		seedRetentionMessage(t, tenantB, other, release, day),
	}

	if err := cleanupTenantReleaseMessages(context.Background(), tenantA, time.Now().Add(-configReleaseMessageRetention)); err != nil {
		t.Fatal(err)
	}
	remaining := remainingMessageIDs(t, tenantA)
	for _, id := range expired {
		if remaining[id] {
			t.Errorf("superseded release message %d older than the retention must be deleted", id)
		}
	}
	for _, id := range kept {
		if !remaining[id] {
			t.Errorf("release message %d is recent or the newest of its namespace and must be kept", id)
		}
	}
	remainingOther := remainingMessageIDs(t, tenantB)
	for _, id := range otherTenant {
		if !remainingOther[id] {
			t.Errorf("cleaning one tenant must not delete release message %d of another tenant", id)
		}
	}
}
