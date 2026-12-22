package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 摘要里的告警渠道和导出类型按查看人的语言显示，搜索也按页面上看到的名称匹配；没有名称的导出类型照原样显示和搜索。
func TestQueueSubjectsAreNamedAndSearchedInTheViewersLanguagePostgres(t *testing.T) {
	tenantID, userID := pgtest.NewTenant(t), snowflake.GenID()
	insert := func(statement string, args ...any) {
		t.Helper()
		if _, err := g.DB().Exec(context.Background(), statement, append([]any{snowflake.GenID(), tenantID}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.monitor_alert_delivery WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID)
	})
	for _, channel := range []string{"inbox", "email", "webhook", "bot"} {
		insert(`INSERT INTO shared.monitor_alert_delivery (id,tenant_id,incident_id,channel,receiver_masked,status) VALUES($1,$2,7,$3,'***','failed')`, channel)
	}
	for _, exportType := range []string{"user", "gen_demo"} {
		insert(`INSERT INTO shared.sys_export_task (id,tenant_id,export_type,file_name,status,created_by) VALUES($1,$2,$3,'a.csv','failed',$4)`, exportType, userID)
	}

	for _, tc := range []struct {
		lang           i18n.Lang
		queue, keyword string
		want           []string
	}{
		{i18n.ZhCN, QueueMonitorDelivery, "", []string{"事件 7 / 机器人 / ***", "事件 7 / Webhook / ***", "事件 7 / 邮件 / ***", "事件 7 / 站内消息 / ***"}},
		{i18n.ZhCN, QueueMonitorDelivery, "邮件", []string{"事件 7 / 邮件 / ***"}},
		{i18n.ZhCN, QueueMonitorDelivery, "email", nil},
		{i18n.EnUS, QueueMonitorDelivery, "EMAIL", []string{"Incident 7 / Email / ***"}},
		{i18n.ZhCN, QueueExport, "", []string{"gen_demo / a.csv", "用户 / a.csv"}},
		{i18n.ZhCN, QueueExport, "用户", []string{"用户 / a.csv"}},
		{i18n.ZhCN, QueueExport, "user", nil},
		{i18n.ZhCN, QueueExport, "gen_", []string{"gen_demo / a.csv"}},
	} {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: userID, Language: string(tc.lang)})
		list, err := New().List(ctx, &model.QueueListInput{Queue: tc.queue, Page: 1, PageSize: 10, Keyword: tc.keyword})
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(list.Items))
		for _, item := range list.Items {
			got = append(got, item.Subject)
		}
		if len(got) != len(tc.want) || list.Total != len(tc.want) {
			t.Fatalf("%s %s %q: subjects = %q, want %q", tc.lang, tc.queue, tc.keyword, got, tc.want)
		}
		for index, want := range tc.want {
			if got[index] != want {
				t.Fatalf("%s %s %q: subjects = %q, want %q", tc.lang, tc.queue, tc.keyword, got, tc.want)
			}
		}
	}
}
