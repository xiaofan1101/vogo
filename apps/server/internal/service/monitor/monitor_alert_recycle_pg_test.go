package monitor

import (
	"context"
	"fmt"
	"strings"

	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 回收站里的规则不计入规则上限：删一条、补满、再恢复，就能把规则数做到上限以上，恢复要与新建一样检查上限。
func TestDeletedMonitorAlertRuleRestoreRespectsTheCapPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", monitorAlertTestKey)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := Monitor().AlertRuleSave(ctx, monitorAlertRuleInput(fmt.Sprintf("恢复上限%d", f.User), "inbox", fmt.Sprint(f.User)))
		if err != nil {
			return err
		}
		if err = Monitor().AlertRuleDelete(ctx, []int64{id}); err != nil {
			return err
		}
		current, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,cooldown_seconds,receivers,status,sort)
			SELECT $1::bigint+g,'default','补满规则'||($1::bigint+g),'cron.failed_count','>',1000,60,1,300,'[]'::jsonb,2,0 FROM generate_series(1,$2::int) g`,
			utility.GenID(), maxTenantMonitorAlertRules-current); err != nil {
			return err
		}
		err = recycleservice.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "monitor:alert-rule", Ids: []int64{id}})
		if err == nil || !strings.Contains(err.Error(), "上限") {
			return fmt.Errorf("restoring a rule over the cap must be rejected, got %v", err)
		}
		return nil
	})
}
