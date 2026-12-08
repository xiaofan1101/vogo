package monitor

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/base/fieldpolicy"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func init() {
	fieldpolicy.RegisterRecordReader("monitor:alert-rule", func(ctx context.Context, tx gdb.TX, id string) (map[string]any, error) {
		var row entity.MonitorAlertRule
		if err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Fields("id,tenant_id,receivers").Where(do.MonitorAlertRule{Id: id, TenantId: bizctx.TenantID(ctx)}).Scan(&row); err != nil {
			return nil, err
		}
		if row.Id == 0 {
			return nil, fieldpolicy.Denied()
		}
		receivers, err := decryptMonitorRuleReceivers(ctx, row)
		if err != nil {
			return nil, err
		}
		return map[string]any{"receivers": receivers}, nil
	})
}
