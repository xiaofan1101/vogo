package monitor

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	recycleservice "vogo/internal/service/system/recycle"
)

// 回收站恢复告警规则会多出一条有效规则，与新建一样受租户规则数上限约束。
func init() {
	recycleservice.RegisterDeletedRestoreHook("monitor_alert_rule", func(ctx context.Context, tx gdb.TX, _ gdb.Record) error {
		return ensureMonitorAlertRuleCapacityTx(ctx, tx, bizctx.TenantID(ctx))
	})
}
