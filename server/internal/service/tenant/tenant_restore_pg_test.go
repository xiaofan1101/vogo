package tenant

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// restoreTestMenuID 是测试套餐里的菜单（用户管理列表）。
const restoreTestMenuID = 2010

// float64CollidingID 返回一个大于 2^53 的奇数编号：它和 +2、+4 的编号转成 float64 会舍入成同一个数
// （这个量级 float64 相邻两个值差 256），用来复现备份按 float64 解析时编号丢精度、撞在一起。
func float64CollidingID() int64 {
	return snowflake.GenID()&^0xFF | 0x11
}

// newPackagedTenant 建一个套餐和用它的租户，经正常的建租户流程，租户带着管理员、角色和菜单（编号都是雪花编号）。
func newPackagedTenant(t *testing.T, ctx context.Context, prefix string) string {
	t.Helper()
	code := fmt.Sprintf("%s_%d", prefix, snowflake.GenID())
	if err := NewTenantPackageService().Create(ctx, &model.TenantPackageCreateInput{Name: code, Code: code, MenuIds: []int64{restoreTestMenuID}, Status: 1}); err != nil {
		t.Fatal(err)
	}
	packageID, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_package WHERE code=$1", code)
	if err != nil {
		t.Fatal(err)
	}
	tenantID := fmt.Sprintf("%s_%d", prefix, snowflake.GenID()%1_000_000_000)
	createTenantNow(t, ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: prefix, ContactName: "联系人", PackageId: packageID.String(), ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: 1}})
	return tenantID
}

// deleteTenantNow 经正常的删除流程删除租户：设为维护、归档并把归档做完（测试不起后台任务）、删除。
func deleteTenantNow(t *testing.T, ctx context.Context, tenantID string) {
	t.Helper()
	if err := Default().SetMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Default().Archive(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := tenantbackup.Default().ProcessExports(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := Default().Delete(ctx, []string{tenantID}); err != nil {
		t.Fatal(err)
	}
}

// deleteTenantAndFindArchive 经正常的删除流程删除租户，返回删除前自动生成的归档编号。
func deleteTenantAndFindArchive(t *testing.T, ctx context.Context, tenantID string) string {
	t.Helper()
	deleteTenantNow(t, ctx, tenantID)
	archiveID, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_backup_record WHERE tenant_id=$1 AND type='archive' AND status='success'", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if archiveID.IsEmpty() {
		t.Fatal("deleting the tenant must leave a finished archive")
	}
	return archiveID.String()
}

func tenantAdminID(t *testing.T, ctx context.Context, tenantID string) int64 {
	t.Helper()
	id, err := g.DB().GetValue(ctx, "SELECT id FROM shared.admin_user WHERE tenant_id=$1 AND username='admin'", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return id.Int64()
}

type restoredTreeRow struct {
	Id       int64  `json:"id"`
	Pid      int64  `json:"pid"`
	TreePath string `json:"tree_path"`
	Name     string `json:"name"`
}

func tenantTreeRows(t *testing.T, ctx context.Context, table, tenantID string) []restoredTreeRow {
	t.Helper()
	var rows []restoredTreeRow
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf("SELECT id, pid, tree_path, name FROM shared.%s WHERE tenant_id=$1 AND deleted_at IS NULL", table), tenantID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// 删除租户时自动生成的删除前归档恢复回原租户：租户回到正常状态，数据和菜单都回来，行的编号不变。
// 修复前查租户当前套餐时带着软删除条件，查不到已删除的租户，套餐为空，恢复报「租户的套餐不存在或已删除」；
// 同租户恢复还会把系统参数等表的编号按 float64 舍入后写回。
func TestRestoringTheArchiveOfADeletedTenantBringsItBackPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rdel")
	configID := float64CollidingID()
	configKey := fmt.Sprintf("restore.check_%d", configID)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO sys_config (id,tenant_id,name,key,value) VALUES ($1,$2,'恢复检查',$3,'1')`, configID, tenantID, configKey)
	archiveID := deleteTenantAndFindArchive(t, ctx, tenantID)

	if _, err := restoreBackupAndWait(ctx, archiveID); err != nil {
		t.Fatalf("restoring a deleted tenant from its archive must succeed: %v", err)
	}
	state, err := g.DB().GetOne(ctx, "SELECT deleted_at IS NULL AS live, archive_status FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if !state["live"].Bool() || state["archive_status"].String() != "active" {
		t.Errorf("the restored tenant must be live and active again, got %v", state.Map())
	}
	restoredConfig, err := g.DB().GetValue(ctx, "SELECT id FROM shared.sys_config WHERE tenant_id=$1 AND key=$2", tenantID, configKey)
	if err != nil {
		t.Fatal(err)
	}
	if restoredConfig.Int64() != configID {
		t.Errorf("restoring into the same tenant must keep row ids exactly, sys_config %d came back as %d", configID, restoredConfig.Int64())
	}
	if menus := tenantTreeRows(t, ctx, "admin_menu", tenantID); len(menus) == 0 {
		t.Error("the restored tenant must get its menus back")
	}
}
