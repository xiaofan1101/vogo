package cron

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/safelog"
)

// 修复前执行失败的错误按 DiagnosticError（%+v）原样入库，再经列表和日志详情返回前端：
// 数据库错误带完整 SQL 和数值参数，gerror 还带 Go 堆栈和构建机路径。现在入库的是通用原因的编码，完整诊断只写服务端日志。
func TestCronFailureStoresAPublicErrorPostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	engine := &CronEngineService{registry: map[string]CronFunc{handler: func(context.Context) error {
		return gerror.WrapCode(gcode.CodeDbOperationError, errors.New("pq: canceling statement due to statement timeout"),
			`SELECT "id" FROM "sys_cron" WHERE "tenant_id"='x' AND "id"=4242`)
	}}}
	if err := NewCronService().RunNow(ctx, id, "cron-public-error-0001"); err != nil {
		t.Fatal(err)
	}
	var run cronExecution
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		run, err = claimCronExecutionTx(ctx, tx, tenant)
		return err
	})
	if run.Id == 0 {
		t.Fatal("the manual run was not claimed")
	}
	engine.executeCronRun(ctx, run)
	var stored string
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(`SELECT error FROM sys_cron_log WHERE tenant_id=$1 AND id=$2`, tenant, run.Id).Value()
		stored = value.String()
		return err
	})
	if stored != safelog.DatabaseErrorKey {
		t.Fatalf("stored cron error = %q, want %q", stored, safelog.DatabaseErrorKey)
	}
	for _, leaked := range []string{"SELECT", "4242", "Stack", ".go:"} {
		if strings.Contains(stored, leaked) {
			t.Fatalf("stored cron error leaked %q: %q", leaked, stored)
		}
	}
}
