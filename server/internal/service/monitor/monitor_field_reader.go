package monitor

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func init() {
	fieldpolicy.RegisterRecordReader("monitor:alert-rule", func(ctx context.Context, tx gdb.TX, id string) (map[string]any, error) {
		var row entity.MonitorAlertRule
		if err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Fields("id,tenant_id,receivers").Where(do.MonitorAlertRule{Id: id, TenantId: bizctx.TenantID(ctx)}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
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
