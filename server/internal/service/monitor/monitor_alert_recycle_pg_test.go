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
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 回收站里的规则不计入规则上限：删一条、补满、再恢复，就能把规则数做到上限以上，恢复要与新建一样检查上限。
func TestDeletedMonitorAlertRuleRestoreRespectsTheCapPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := Default().AlertRuleCreate(ctx, monitorAlertRuleInput(fmt.Sprintf("恢复上限%d", f.User), "inbox", fmt.Sprint(f.User)))
		if err != nil {
			return err
		}
		if err = Default().AlertRuleDelete(ctx, []int64{id}); err != nil {
			return err
		}
		current, err := dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO monitor_alert_rule (id,tenant_id,name,metric,comparator,threshold,window_minutes,consecutive_hits,cooldown_seconds,receivers,status)
			SELECT $1::bigint+g,'default','补满规则'||($1::bigint+g),'cron.failed_count','>',1000,60,1,300,'[]'::jsonb,2 FROM generate_series(1,$2::int) g`,
			snowflake.GenID(), maxTenantMonitorAlertRules-current); err != nil {
			return err
		}
		err = recycleservice.New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "monitor:alert-rule", Ids: []int64{id}})
		if err == nil || !strings.Contains(err.Error(), "上限") {
			return fmt.Errorf("restoring a rule over the cap must be rejected, got %v", err)
		}
		return nil
	})
}

// 按告警规则名称搜索不区分大小写。
func TestMonitorAlertRuleNameSearchIgnoresCasePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("CPU 过高%d", f.User)
		id, err := Default().AlertRuleCreate(ctx, monitorAlertRuleInput(name, "inbox", fmt.Sprint(f.User)))
		if err != nil {
			return err
		}
		found, err := Default().AlertRuleList(ctx, &model.MonitorAlertRuleListInput{Name: strings.ToLower(name), Page: 1, PageSize: 20})
		if err != nil {
			return err
		}
		if found.Total != 1 || len(found.Items) != 1 || found.Items[0].Id != id {
			return fmt.Errorf("search results = %+v (total %d), want only rule %d", found.Items, found.Total, id)
		}
		return nil
	})
}
