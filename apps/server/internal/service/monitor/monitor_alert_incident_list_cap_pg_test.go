package monitor

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

// 告警事件只增不减，一个租户能有几百万条：页面列表的总数只数到 pgmodel.ListTotalCap 条，超过时停在上限并标「已封顶」，
// 翻到上限以后的页拒绝；页面带 exactTotal 再请求一次时数全。
func TestAlertIncidentListTotalStopsAtTheCapAndCountsAllOnRequestPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	rows := pgmodel.ListTotalCap + 1
	base := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.monitor_alert_incident
		(id, tenant_id, rule_id, dedupe_key, metric, status, started_at, last_seen_at)
		SELECT $1::bigint + n, $2, $1::bigint, 'cap-' || n, 'cpu', 'resolved', NOW(), NOW() FROM generate_series(1, $3::int) AS n`,
		base, tenant.id, rows); err != nil {
		t.Fatal(err)
	}

	list, err := Monitor().AlertIncidentList(tenant.ctx, &model.MonitorAlertIncidentListInput{Page: 1, PageSize: 20})

	if err != nil {
		t.Fatal(err)
	}
	if list.Total != pgmodel.ListTotalCap || !list.TotalCapped || len(list.Items) != 20 {
		t.Fatalf("the total must stop at the cap %d, got total=%d capped=%v items=%d", pgmodel.ListTotalCap, list.Total, list.TotalCapped, len(list.Items))
	}
	if _, err = Monitor().AlertIncidentList(tenant.ctx, &model.MonitorAlertIncidentListInput{Page: pgmodel.ListTotalCap/20 + 1, PageSize: 20}); err == nil {
		t.Fatal("a page beyond the cap must be rejected")
	}
	exact, err := Monitor().AlertIncidentList(pgmodel.WithExactListTotal(tenant.ctx, true), &model.MonitorAlertIncidentListInput{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if exact.Total != rows || exact.TotalCapped || len(exact.Items) != 20 {
		t.Fatalf("an exact total must count every incident, got total=%d capped=%v items=%d", exact.Total, exact.TotalCapped, len(exact.Items))
	}
}
