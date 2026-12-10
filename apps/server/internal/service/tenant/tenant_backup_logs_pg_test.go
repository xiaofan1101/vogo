package tenant

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复备份不动日志：备份之后写下的操作日志、登录日志和会员登录日志恢复后都还在，备份里的日志也不会再写一遍。
// 修复前恢复先清空租户的全部表再写回备份，备份之后的日志被抹掉，恢复一次就能删掉日志。
func TestRestoreKeepsTheTenantsLogsPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	code := fmt.Sprintf("logs_%d", snowflake.GenID())
	if err := TenantPackage().Edit(ctx, &model.TenantPackageEditInput{Name: code, Code: code, MenuIds: []int64{2010}, Status: 1}); err != nil {
		t.Fatal(err)
	}
	packageID, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_package WHERE code=$1", code)
	if err != nil {
		t.Fatal(err)
	}
	tenantID := fmt.Sprintf("restore_logs_%d", snowflake.GenID()%1_000_000_000)
	if _, err = Tenant().Edit(ctx, &model.TenantEditInput{Id: tenantID, Name: "日志租户", ContactName: "联系人", PackageId: packageID.String(),
		ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: 1}); err != nil {
		t.Fatal(err)
	}
	beforeBackup := writeTenantLogs(t, ctx, tenantID)
	backup, err := tenantbackup.TenantBackup().ExportArchive(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}
	afterBackup := writeTenantLogs(t, ctx, tenantID)
	if _, err = tenantbackup.TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backup.Id}); err != nil {
		t.Fatal(err)
	}
	for table, ids := range beforeBackup {
		for _, id := range []int64{ids, afterBackup[table]} {
			count, err := tenantLogCount(ctx, tenantID, table, id)
			if err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Fatalf("restoring a backup must keep every %s row exactly once, row %d has %d copies", table, id, count)
			}
		}
	}
}

// writeTenantLogs 给租户写一条操作日志、一条登录日志和一条会员登录日志，返回各表新行的编号。
func writeTenantLogs(t *testing.T, ctx context.Context, tenantID string) map[string]int64 {
	t.Helper()
	ids := map[string]int64{"sys_log": snowflake.GenID(), "sys_login_log": snowflake.GenID(), "tenant_member_login_log": snowflake.GenID()}
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: ids["sys_log"], TenantId: tenantID, Title: "log", Method: "POST", Url: "/x", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: ids["sys_login_log"], TenantId: tenantID, Username: "admin", Status: 1}).Insert(); err != nil {
			return err
		}
		_, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{Id: ids["tenant_member_login_log"], TenantId: tenantID, Username: "member", Success: true}).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return ids
}

func tenantLogCount(ctx context.Context, tenantID, table string, id int64) (count int, err error) {
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		count, err = tx.Model(table).Ctx(ctx).Where("tenant_id", tenantID).Where("id", id).Count()
		return err
	})
	return count, err
}
