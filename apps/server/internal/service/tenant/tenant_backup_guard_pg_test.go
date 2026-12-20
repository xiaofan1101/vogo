package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// platformAdminContext 是平台超级管理员（初始化数据里的 admin，ID 1）经过操作日志中间件的请求上下文。
func platformAdminContext() context.Context {
	return withOperationLog(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"}))
}

// withOperationLog 模拟经过操作日志中间件的请求：交给操作日志的变更有地方收。
func withOperationLog(ctx context.Context) context.Context {
	ctx, _ = operlog.WithRecorder(ctx, 0)
	return ctx
}

// useLocalBackupDirectory 把备份写到临时目录，测试结束后恢复原配置。
func useLocalBackupDirectory(t *testing.T) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"tenant": map[string]any{"backup": map[string]any{"path": t.TempDir(), "driver": "local"}}})
	adapter, err := gcfg.NewAdapterContent(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// 修复前备份导出和恢复都不排除平台租户 default：有导出和下载权限的人能拿到全部平台管理员的密码哈希，
// 恢复则把平台账号、角色、菜单和操作日志回滚到备份时的状态。
func TestBackupRejectsThePlatformTenantPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	if _, err := tenantbackup.Default().Export(ctx, &model.TenantBackupExportInput{TenantId: consts.DefaultTenantId}); err == nil {
		t.Fatal("exporting the platform tenant must be rejected")
	}
	id := fmt.Sprint(snowflake.GenID())
	// 备份只能恢复回它所属的租户：属于平台租户的备份记录（例如直接写进库的）恢复时拒绝。
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_backup_record (id,tenant_id,type,status,path,driver) VALUES ($1,$2,'manual','success','/nonexistent/backup.zip','local')`, id, consts.DefaultTenantId); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE id=$1", id)
	})
	_, err := tenantbackup.Default().Restore(ctx, &model.TenantBackupRestoreInput{Id: id})
	if e := bizfixture.ExpectClientError(err, "tenant.platform_tenant_cannot_restore_backup"); e != nil {
		t.Fatal(e)
	}
}

// 修复前同租户恢复把菜单、角色授权和配额覆盖一并回滚：租户降级套餐后再恢复旧备份，会保留超出当前套餐的菜单。
// 现在恢复后按租户当前的套餐重新同步菜单，配额和交易类记录不跟着回滚。
func TestSameTenantRestoreFollowsTheCurrentPackagePostgres(t *testing.T) {
	pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	suffix := fmt.Sprint(snowflake.GenID())
	full, reduced := "full_"+suffix, "reduced_"+suffix
	const userList, roleList = 2010, 2020
	for id, menus := range map[string][]int64{full: {userList, roleList}, reduced: {userList}} {
		if err := NewTenantPackageService().Create(ctx, &model.TenantPackageCreateInput{Name: id, Code: id, MenuIds: menus, Status: 1}); err != nil {
			t.Fatal(err)
		}
	}
	packageID := func(code string) string {
		value, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_package WHERE code=$1", code)
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}
	fullID, reducedID := packageID(full), packageID(reduced)
	tenantID := fmt.Sprintf("restore_%d", snowflake.GenID()%1_000_000_000)
	createTenantNow(t, ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "恢复租户", ContactName: "联系人", PackageId: fullID, ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: 1}})
	backup, err := exportTenantBackupNow(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, "UPDATE public.tenant SET quota_max_users=9 WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	// 备份之后才保存的会员短信登录配置：恢复不回滚认证状态，这一行要保留。
	smsLogin := `{"enabled":false,"configVersion":3}`
	if err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return systemconfig.New().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: tenantID, Key: systemconfig.MemberSMSLoginKey, Value: smsLogin, Name: "会员短信登录", Group: "member", Type: "json"})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = Default().Update(ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "恢复租户", ContactName: "联系人", PackageId: reducedID, GraceDays: 7}}); err != nil {
		t.Fatal(err)
	}
	if _, err = NewTenantPackageService().Sync(ctx, &model.TenantPackageSyncInput{Id: reducedID, RemoveMissing: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = restoreBackupAndWait(ctx, backup.Id); err != nil {
		t.Fatal(err)
	}
	roleMenus, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.admin_menu WHERE tenant_id=$1 AND auth_code='system:role:list' AND deleted_at IS NULL", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if roleMenus.Int() != 0 {
		t.Fatal("restoring an old backup must not bring back menus outside the tenant's current package")
	}
	var kept string
	if err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		kept = systemconfig.New().RuntimeStringForTenantTx(ctx, tx, tenantID, systemconfig.MemberSMSLoginKey, "")
		return nil
	}); err != nil || kept != smsLogin {
		t.Fatalf("restoring a backup must keep the current SMS login setting, got %q (%v)", kept, err)
	}
	quota, err := g.DB().GetValue(ctx, "SELECT quota_max_users FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if quota.Int() != 9 {
		t.Fatal("restoring a backup must not roll back the platform's quota overrides")
	}
}
