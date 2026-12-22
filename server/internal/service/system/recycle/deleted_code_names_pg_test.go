package recycle

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 回收站里存代码的列（告警指标、存储方式、依赖条件等）按查看人的语言显示名称，关键字也按页面上看到的名称匹配；
// 没有名称的代码照原样显示和搜索。
func TestDeletedDataCodesAreNamedAndSearchedInTheViewersLanguagePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		insert := func(statement string, args ...any) error {
			_, err := tx.Exec(statement, append([]any{snowflake.GenID(), consts.DefaultTenantId}, args...)...)
			return err
		}
		for name, metric := range map[string]string{"code-name-a": "host.cpu_percent", "code-name-b": "queue.backlog_seconds"} {
			if err := insert(`INSERT INTO shared.monitor_alert_rule (id,tenant_id,name,metric,threshold,deleted_at) VALUES($1,$2,$3,$4,1,now())`, name, metric); err != nil {
				return err
			}
		}
		for name, driver := range map[string]string{"code-name-a.png": "oss", "code-name-b.png": "legacy_disk"} {
			if err := insert(`INSERT INTO shared.sys_attachment (id,tenant_id,name,url,ext,driver,deleted_at) VALUES($1,$2,$3,'/x','png',$4,now())`, name, driver); err != nil {
				return err
			}
		}
		for i, condition := range []string{"success", "failure"} {
			if err := insert(`INSERT INTO shared.job_dependency (id,tenant_id,parent_job_id,child_job_id,condition,deleted_at) VALUES($1,$2,$3,$4,$5,now())`, 900001+i, 900011+i, condition); err != nil {
				return err
			}
		}

		for _, tc := range []struct {
			lang                     i18n.Lang
			resource, field, keyword string
			want                     []string
		}{
			{i18n.ZhCN, "monitor:alert-rule", "metric", "code-name-", []string{"主机 CPU 使用率（%）", "队列积压时长（秒）"}},
			{i18n.ZhCN, "monitor:alert-rule", "metric", "主机 cpu", []string{"主机 CPU 使用率（%）"}},
			{i18n.ZhCN, "monitor:alert-rule", "metric", "cpu_percent", nil},
			{i18n.EnUS, "monitor:alert-rule", "metric", "host cpu", []string{"Host CPU usage (%)"}},
			{i18n.ZhCN, "system:attachment", "driver", "code-name-", []string{"OSS（阿里云）", "legacy_disk"}},
			{i18n.ZhCN, "system:attachment", "driver", "阿里云", []string{"OSS（阿里云）"}},
			{i18n.ZhCN, "system:attachment", "driver", "legacy_", []string{"legacy_disk"}},
			{i18n.ZhCN, "job-center:dependency", "condition", "父任务失败", []string{"父任务失败后"}},
			{i18n.ZhCN, "job-center:dependency", "condition", "failure", nil},
		} {
			viewer := bizctx.WithValues(ctx, bizctx.Values{Language: string(tc.lang)})
			list, err := New().List(viewer, &model.DeletedDataListInput{Resource: tc.resource, Keyword: tc.keyword, Page: 1, PageSize: 20})
			if err != nil {
				return err
			}
			var got []string
			for _, item := range list.Items {
				got = append(got, item.Values[tc.field])
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) || list.Total != len(tc.want) {
				return fmt.Errorf("%s %s %q: %s = %q, want %q", tc.lang, tc.resource, tc.keyword, tc.field, got, tc.want)
			}
		}
		return nil
	})
}
