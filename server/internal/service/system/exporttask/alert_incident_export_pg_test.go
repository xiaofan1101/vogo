package exporttask

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 告警事件的导出文件按创建人的界面语言写表头、指标和状态，不写代码；隐藏的字段仍按列名去掉。
// 文件由后台任务生成，执行时没有请求语言，用的是创建任务时记下的语言。
func TestAlertIncidentExportIsWrittenInTheCreatorsLanguagePostgres(t *testing.T) {
	useTempExportStorage(t)
	var actor int64
	cleanupGeneratedFilesOf(t, &actor)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		actor = f.Actor
		input, err := exportActor(ctx, tx, f, []string{"system:export:create", "monitor:alert:list"})
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id IN (?)", dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("role_id").Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor})).
			Data(do.AdminRole{FieldPermissions: gjson.New([]string{"monitor:alert-incident.thresholdValue:hidden"})}).Update(); err != nil {
			return err
		}
		ruleID := snowflake.GenID()
		for _, status := range []string{"resolved", "acknowledged", "firing"} {
			id := snowflake.GenID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO monitor_alert_incident (id,tenant_id,rule_id,metric,status,current_value,threshold_value,dedupe_key,summary,started_at,last_seen_at,created_at)
				VALUES($1,$2,$3,'telemetry.dropped',$4,5,1,$5,'x',NOW(),NOW(),clock_timestamp())`, id, consts.DefaultTenantId, ruleID, status, fmt.Sprint(id)); err != nil {
				return err
			}
		}
		input.ExportType, input.Query = "alert_incident", map[string]any{"ruleId": fmt.Sprint(ruleID)}
		for _, tc := range []struct {
			lang         i18n.Lang
			header, rows string
		}{
			{i18n.ZhCN, "事件 ID,规则 ID,规则名称,指标,状态,当前值,发生次数,开始时间,最后触发时间,确认时间,解决时间",
				"丢弃采样数/触发中 丢弃采样数/已确认 丢弃采样数/已解决"},
			{i18n.EnUS, "Incident ID,Rule ID,Rule name,Metric,Status,Current value,Occurrences,Started at,Last seen,Acknowledged at,Resolved at",
				"Dropped samples/Firing Dropped samples/Acknowledged Dropped samples/Resolved"},
		} {
			id, err := New().Create(bizctx.WithValues(ctx, bizctx.Values{Language: string(tc.lang)}), input)
			if err != nil {
				return err
			}
			if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id}).Data(do.SysExportTask{Status: "running"}).Update(); err != nil {
				return err
			}
			var task entity.SysExportTask
			if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id}).Scan(&task); err != nil {
				return err
			}
			if err := New().processClaimed(ctx, task); err != nil {
				return err
			}
			content, err := downloadContent(ctx, id)
			if err != nil {
				return err
			}
			records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\ufeff"))).ReadAll()
			if err != nil {
				return err
			}
			rows := make([]string, 0, len(records))
			for _, record := range records[1:] {
				rows = append(rows, record[3]+"/"+record[4])
			}
			if header := strings.Join(records[0], ","); header != tc.header || strings.Join(rows, " ") != tc.rows {
				return fmt.Errorf("%s export: header %q rows %q, want %q and %q", tc.lang, header, rows, tc.header, tc.rows)
			}
		}
		return nil
	})
}
