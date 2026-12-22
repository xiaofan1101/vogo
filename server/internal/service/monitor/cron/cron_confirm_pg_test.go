package cron

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

func insertCronLogFixture(t *testing.T, ctx context.Context, tenant string, taskID int64, handler string, status int) int64 {
	t.Helper()
	id := snowflake.GenID()
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO sys_cron_log (id,tenant_id,task_name,invoke_target,status,task_id,definition_version,trigger_kind,request_id)
			VALUES($1,$2,'调度回归',$3,$4,$5,1,'manual',$6)`, id, tenant, handler, status, taskID, fmt.Sprintf("confirm:%d", id))
		return err
	})
	return id
}

func TestCronConfirmUnknownResultPostgres(t *testing.T) {
	ctx, tenant, taskID, handler := newCronQueueFixture(t)
	actor := snowflake.GenID()
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: actor})
	unknown := insertCronLogFixture(t, ctx, tenant, taskID, handler, cronUnknown)
	failed := insertCronLogFixture(t, ctx, tenant, taskID, handler, cronFailed)

	if err := NewCronService().ConfirmLog(ctx, unknown, false, " "); err == nil {
		t.Fatal("confirming an unknown result requires a note")
	}
	if err := NewCronService().ConfirmLog(ctx, unknown, false, "外部系统核对未生效"); err != nil {
		t.Fatal(err)
	}
	// 请求链路里日志详情运行在租户事务内。
	var item *model.CronLogItem
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		item, err = NewCronService().LogDetail(ctx, unknown)
		return err
	})
	if item.Status != cronFailed || item.ConfirmRemark != "外部系统核对未生效" || item.ConfirmedBy != actor || item.ConfirmedAt == nil {
		t.Fatalf("confirmed result must be recorded with who and why, got %+v", item)
	}
	if err := NewCronService().ConfirmLog(ctx, failed, true, "误报"); err == nil || !strings.Contains(err.Error(), "结果未知") {
		t.Fatalf("only unknown results can be confirmed, got %v", err)
	}
}
