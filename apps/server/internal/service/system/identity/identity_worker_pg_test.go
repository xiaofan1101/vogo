package identity

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// readWorkerDirectory 代替外部目录，不连 HR 系统：每次返回一份新的快照，两个部门（运维在研发下面）和一名在运维的员工。
func readWorkerDirectory(context.Context, directory.Config) (directory.Snapshot, error) {
	return directory.Snapshot{
		Departments: []directory.Department{{ID: "rd", Name: "研发"}, {ID: "ops", Name: "运维", ParentID: "rd"}},
		Users:       []directory.User{{ID: "u1", Username: "worker_zhangsan", Name: "张三", Active: true, DepartmentIDs: []string{"ops"}}},
	}, nil
}

// newWorkerIdentitySource 在已提交的新租户里建一个启用的 HR 身份源（独立组织模式），返回租户上下文、租户号和身份源编号。
// nextSyncAt 为空表示已经到期，worker 会自己排一次定时同步。数据随租户分区一起删除。
func newWorkerIdentitySource(t *testing.T, nextSyncAt *gtime.Time) (context.Context, string, int64) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	id := snowflake.GenID()
	settings, err := identityJSON(ctx, tenant, id, IdentityConfigPurpose, directory.Config{Kind: "moka",
		Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}})
	if err != nil {
		t.Fatal(err)
	}
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: tenant, Name: "人事系统", Kind: "moka",
			Status: 1, Version: 1, Settings: settings, NextSyncAt: nextSyncAt}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, tenant, id
}

// sourceDepartmentCount 返回身份源已经落到本地的部门数（含根部门）。
func sourceDepartmentCount(t *testing.T, tenant string, source int64) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.admin_dept WHERE tenant_id=$1 AND identity_source_id=$2", tenant, source)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

// 预览同步：worker 领到排队的预览，读目录（这里用假的读取函数代替外部目录），逐项记下将要发生的变更，运行改成「待确认」，
// 快照加密保存。预览不动任何部门和人员，要管理员看过明细、确认后才应用。
func TestIdentityPreviewRunRecordsPlannedChangesWithoutApplyingPostgres(t *testing.T) {
	ctx, tenant, source := newWorkerIdentitySource(t, gtime.New(time.Now().Add(time.Hour)))
	var run int64
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		run, err = enqueueIdentitySyncTx(ctx, tx, entity.AdminIdentitySource{Id: source, TenantId: tenant, Version: 1, Kind: "moka"}, "preview")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = IdentitySource().processIdentitySyncWithReader(ctx, source, readWorkerDirectory); err != nil {
		t.Fatal(err)
	}

	state, err := g.DB().GetOne(ctx, "SELECT status,error_message,snapshot::text AS snapshot,summary->>'users' AS users,summary->>'departments' AS departments FROM shared.admin_identity_sync_run WHERE tenant_id=$1 AND id=$2", tenant, run)
	if err != nil {
		t.Fatal(err)
	}
	if state["status"].String() != "ready" || state["error_message"].String() != "" || state["users"].Int() != 1 || state["departments"].Int() != 2 {
		t.Fatalf("the preview run = %v, want ready with 1 user and 2 departments", state)
	}
	if snapshot := state["snapshot"].String(); strings.Contains(snapshot, "张三") || strings.Contains(snapshot, "worker_zhangsan") {
		t.Fatal("the preview snapshot is stored in plain text, want it encrypted")
	}
	items, err := g.DB().GetAll(ctx, "SELECT object_type||':'||external_id||':'||action AS item FROM shared.admin_identity_sync_item WHERE tenant_id=$1 AND run_id=$2 ORDER BY object_type,external_id", tenant, run)
	if err != nil {
		t.Fatal(err)
	}
	planned := make([]string, 0, len(items))
	for _, item := range items {
		planned = append(planned, item["item"].String())
	}
	if got, want := strings.Join(planned, ","), "department:ops:create,department:rd:create,user:u1:create"; got != want {
		t.Fatalf("the preview planned %s, want %s", got, want)
	}
	if count := sourceDepartmentCount(t, tenant, source); count != 0 {
		t.Fatalf("the preview created %d local departments, want none before confirmation", count)
	}
}

// 定时同步：身份源到期后 worker 自己排一次定时运行并推迟下次同步时间，读目录成功后尝试自动应用。这个配置版本从没被
// 人工确认应用过，自动应用被拒：运行停在「待确认」并写明自动应用没有完成，目录里的部门一个都没落到本地。
// 防的是管理员没看过的目录配置，第一次定时同步就直接改组织架构和账号。
func TestScheduledIdentitySyncIsNotAutoAppliedBeforeAConfirmedApplyPostgres(t *testing.T) {
	ctx, tenant, source := newWorkerIdentitySource(t, nil)

	if err := IdentitySource().processIdentitySyncWithReader(ctx, source, readWorkerDirectory); err != nil {
		t.Fatal(err)
	}

	runs, err := g.DB().GetAll(ctx, "SELECT mode,status,error_message FROM shared.admin_identity_sync_run WHERE tenant_id=$1 AND source_id=$2", tenant, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0]["mode"].String() != "scheduled" || runs[0]["status"].String() != "ready" ||
		runs[0]["error_message"].String() != "identity.run_auto_apply_incomplete" {
		t.Fatalf("the due source produced runs %v, want one scheduled run left ready with identity.run_auto_apply_incomplete", runs)
	}
	next, err := g.DB().GetValue(ctx, "SELECT next_sync_at > NOW() FROM shared.admin_identity_source WHERE tenant_id=$1 AND id=$2", tenant, source)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Bool() {
		t.Fatal("the worker must push the next sync into the future after scheduling this one")
	}
	if count := sourceDepartmentCount(t, tenant, source); count != 0 {
		t.Fatalf("the refused auto apply created %d local departments, want none", count)
	}
}
