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
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复备份不动日志：备份之后写下的各类日志、按日志对待的记录和流水恢复后都还在，备份里的也不会再写一遍；
// 会员的积分和余额也不回滚，和流水对得上。修复前恢复先清空租户的全部表再写回备份，备份之后的日志被抹掉，
// 会员的积分和余额退回备份时的值。
func TestRestoreKeepsTheTenantsLogsPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	code := fmt.Sprintf("logs_%d", snowflake.GenID())
	if err := NewTenantPackageService().Create(ctx, &model.TenantPackageCreateInput{Name: code, Code: code, MenuIds: []int64{2010}, Status: 1}); err != nil {
		t.Fatal(err)
	}
	packageID, err := g.DB().GetValue(ctx, "SELECT id FROM public.tenant_package WHERE code=$1", code)
	if err != nil {
		t.Fatal(err)
	}
	tenantID := fmt.Sprintf("restore_logs_%d", snowflake.GenID()%1_000_000_000)
	createTenantNow(t, ctx, &model.TenantUpdateInput{Id: tenantID, TenantCreateInput: model.TenantCreateInput{Name: "日志租户", ContactName: "联系人", PackageId: packageID.String(), ExpireAt: time.Now().AddDate(1, 0, 0).Format(time.RFC3339), GraceDays: 7, Status: 1}})
	memberID := snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member (id,tenant_id,user_id,username,points,balance,local_login_enabled) VALUES ($1,$2,'ab12345678',$3,10,100,false)`,
		memberID, tenantID, fmt.Sprintf("restore_member_%d", memberID))
	beforeBackup := writeTenantLogs(t, ctx, tenantID, memberID)
	backup, err := exportTenantBackupNow(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}
	afterBackup := writeTenantLogs(t, ctx, tenantID, memberID)
	execTenantSQL(t, ctx, tenantID, `UPDATE tenant_member SET points=15,balance=150 WHERE tenant_id=$1 AND id=$2`, tenantID, memberID)
	if _, err = restoreBackupAndWait(ctx, backup.Id); err != nil {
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
	var wallet struct{ Points, Balance int64 }
	if err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return tx.Ctx(ctx).Raw(`SELECT points, balance FROM tenant_member WHERE tenant_id=$1 AND id=$2`, tenantID, memberID).Scan(&wallet)
	}); err != nil {
		t.Fatal(err)
	}
	if wallet.Points != 15 || wallet.Balance != 150 {
		t.Fatalf("restoring a backup must keep the member's current points and balance, got %+v", wallet)
	}
}

// execTenantSQL 在租户上下文里执行一条语句；按日志对待的记录用原始 SQL 写，只填必需的列。
func execTenantSQL(t *testing.T, ctx context.Context, tenantID, statement string, args ...any) {
	t.Helper()
	if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, statement, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// writeTenantLogs 给租户的每类日志、几种按日志对待的记录和积分流水各写一条，返回各表新行的编号。系统任务日志只属于平台，
// 租户没有，不在这里。
func writeTenantLogs(t *testing.T, ctx context.Context, tenantID string, memberID int64) map[string]int64 {
	t.Helper()
	ids := map[string]int64{"sys_log": snowflake.GenID(), "sys_login_log": snowflake.GenID(), "tenant_member_login_log": snowflake.GenID(),
		"sms_send_log": snowflake.GenID(), "job_log_chunk": snowflake.GenID(), "job_execution": snowflake.GenID(),
		"sys_config_change": snowflake.GenID(), "tenant_member_points_log": snowflake.GenID()}
	execTenantSQL(t, ctx, tenantID, `INSERT INTO job_execution (id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status)
		VALUES ($1,$2,1,1,'code','name','manual',$3,'succeeded')`, ids["job_execution"], tenantID, fmt.Sprintf("restore-%d", ids["job_execution"]))
	execTenantSQL(t, ctx, tenantID, `INSERT INTO sys_config_change (id,tenant_id,config_key) VALUES ($1,$2,'restore.key')`, ids["sys_config_change"], tenantID)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member_points_log (id,tenant_id,member_id,points,balance,change_type) VALUES ($1,$2,$3,5,15,'checkin')`,
		ids["tenant_member_points_log"], tenantID, memberID)
	if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: ids["sys_log"], TenantId: tenantID, Title: "log", Method: "POST", Url: "/x", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: ids["sys_login_log"], TenantId: tenantID, Username: "admin", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{Id: ids["tenant_member_login_log"], TenantId: tenantID, Username: "member", Success: true}).Insert(); err != nil {
			return err
		}
		if _, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: ids["sms_send_log"], TenantId: tenantID, RequestId: fmt.Sprintf("restore-logs-%d", ids["sms_send_log"]),
			TemplateCode: "code", PhoneMasked: "138****0000", PhoneHash: "hash", Status: "sent"}).Insert(); err != nil {
			return err
		}
		_, err := dao.JobLogChunk.Ctx(ctx).TX(tx).Data(do.JobLogChunk{Id: ids["job_log_chunk"], TenantId: tenantID, ExecutionId: 1, AttemptId: ids["job_log_chunk"], Seq: 0,
			Stream: "stdout", Level: "info", Content: "log"}).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// 任务执行和日志分片只为验证恢复不动日志，指向的任务、运行环境和执行记录都不存在。测试租户留在库里，
	// 跑完要删掉这两行，否则同一个库接着跑维护包时孤儿巡检会把它们报成孤儿。
	t.Cleanup(func() {
		execTenantSQL(t, context.Background(), tenantID, `DELETE FROM job_log_chunk WHERE tenant_id=$1 AND id=$2`, tenantID, ids["job_log_chunk"])
		execTenantSQL(t, context.Background(), tenantID, `DELETE FROM job_execution WHERE tenant_id=$1 AND id=$2`, tenantID, ids["job_execution"])
	})
	return ids
}

func tenantLogCount(ctx context.Context, tenantID, table string, id int64) (count int, err error) {
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		count, err = tx.Model(table).Ctx(ctx).Where("tenant_id", tenantID).Where("id", id).Count()
		return err
	})
	return count, err
}
