package auditlog

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// countDeleteStatements 统计执行过的 DELETE 语句条数。
func countDeleteStatements(statements []string, table string) int {
	count := 0
	for _, statement := range statements {
		text := strings.TrimSpace(statement)
		if strings.HasPrefix(strings.ToUpper(text), "DELETE") && strings.Contains(text, table) {
			count++
		}
	}
	return count
}

// batchesFor 返回按批次大小删除 total 条候选记录需要的批数。
func batchesFor(total int) int {
	return (total + logDeleteBatchSize - 1) / logDeleteBatchSize
}

// 清空登录日志按主键分批删除：每条 DELETE 只覆盖一批主键区间，大租户清空时单条语句不会超过请求语句超时；
// 计入失败锁定的记录无论落在哪一批都保留，其余记录全部删除。
func TestLoginLogCleanDeletesInBoundedBatchesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantId := consts.DefaultTenantId
		old := gtime.Now().Add(-48 * time.Hour)
		rows := make([]do.SysLoginLog, 0, logDeleteBatchSize+1)
		for range logDeleteBatchSize + 1 {
			rows = append(rows, do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenantId, Username: f.Username, Status: 1, Msg: "auth.login_succeeded", LoginTime: old})
		}
		// 计入锁定的失败记录分别放在第一批和最后一批里。
		counting := []int64{rows[0].Id.(int64), rows[len(rows)-1].Id.(int64)}
		for i := range rows {
			if rows[i].Id == counting[0] || rows[i].Id == counting[1] {
				rows[i].Status, rows[i].Msg, rows[i].LoginTime = 2, LoginCredentialFailureKey, gtime.Now()
			}
		}
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(rows).Batch(1000).Insert(); err != nil {
			return err
		}
		total, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).Count()
		if err != nil {
			return err
		}
		retainedBefore, err := WhereLockCountingLoginFailures(dao.SysLoginLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId), "", LoginFailureWindowStartTx(ctx, tx, tenantId)).Count()
		if err != nil {
			return err
		}

		var output *model.LoginLogDeleteOutput
		statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) error {
			var err error
			output, err = LoginLog().Clean(ctx)
			return err
		})
		if err != nil {
			return err
		}
		if got, want := countDeleteStatements(statements, "sys_login_log"), batchesFor(total); got != want {
			return fmt.Errorf("cleaning %d login logs must run %d bounded DELETE statements, got %d", total, want, got)
		}
		if output.Retained != retainedBefore || output.Deleted != total-retainedBefore {
			return fmt.Errorf("clean must delete %d logs and retain %d lock-counting failures, got %+v", total-retainedBefore, retainedBefore, output)
		}
		remaining, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).Count()
		if err != nil {
			return err
		}
		if remaining != retainedBefore {
			return fmt.Errorf("only the %d lock-counting failures may remain, got %d rows", retainedBefore, remaining)
		}
		return assertRows(ctx, tx, counting, true)
	})
}

// 清空操作日志同样按主键分批删除；仍在执行中的记录（状态 3）不删除。
func TestOperLogCleanDeletesInBoundedBatchesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantId := consts.DefaultTenantId
		rows := make([]do.SysLog, 0, logDeleteBatchSize+1)
		for range logDeleteBatchSize + 1 {
			rows = append(rows, do.SysLog{Id: snowflake.GenID(), TenantId: tenantId, UserId: f.User, Username: f.Username, Title: "batch", Method: "POST", Url: "/x", Status: 1})
		}
		running := rows[len(rows)/2].Id.(int64)
		rows[len(rows)/2].Status = 3
		if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(rows).Batch(1000).Insert(); err != nil {
			return err
		}
		total, err := dao.SysLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).Count()
		if err != nil {
			return err
		}
		unfinished, err := dao.SysLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).WhereNotIn("status", []int{1, 2}).Count()
		if err != nil {
			return err
		}

		statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) error { return OperLog().Clean(ctx) })
		if err != nil {
			return err
		}
		if got, want := countDeleteStatements(statements, "sys_log"), batchesFor(total); got != want {
			return fmt.Errorf("cleaning %d operation logs must run %d bounded DELETE statements, got %d", total, want, got)
		}
		remaining, err := dao.SysLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).Count()
		if err != nil {
			return err
		}
		if remaining != unfinished {
			return fmt.Errorf("only the %d unfinished logs may remain, got %d rows", unfinished, remaining)
		}
		kept, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: tenantId, Id: running}).Count()
		if err != nil || kept != 1 {
			return fmt.Errorf("the running log must be kept, count=%d err=%v", kept, err)
		}
		return nil
	})
}
