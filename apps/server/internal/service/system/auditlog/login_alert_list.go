package auditlog

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

func (s *LoginLogService) Alerts(ctx context.Context, in model.LoginAlertInput) (*model.LoginAlertOutput, error) {
	tenant := bizctx.TenantID(ctx)
	var result *model.LoginAlertOutput
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		logs := dao.SysLoginLog.Ctx(ctx).TX(tx).As("l").Where(do.SysLoginLog{TenantId: tenant})
		logs = applyLogAccountScope(ctx, tx, logs, tenant, scope)
		result, err = QueryLoginAlerts(ctx, logs, in, false)
		return err
	})
	return result, err
}

// QueryLoginAlerts 接收已应用租户和账号范围的查询。汇总和分页复用相同过滤条件，
// 只读取登录时保存的原因，避免重新解析历史地点或扫描通知正文。
func QueryLoginAlerts(ctx context.Context, logs *gdb.Model, in model.LoginAlertInput, member bool) (*model.LoginAlertOutput, error) {
	if err := pgmodel.CheckListPage(pgmodel.WithCappedListTotal(ctx), in.Page, in.PageSize); err != nil {
		return nil, err
	}
	period, err := listfilter.ParseInclusiveTimeRange(in.BeginTime, in.EndTime)
	if err != nil {
		return nil, err
	}
	resource, account, stamp, device := "security:login-log", "user_id", "login_time", "browser,os"
	if member {
		resource, account, stamp, device = "member:login-log", "member_id", "created_at", "user_agent"
	}
	policy, err := systemaccess.FieldPolicyForResource(ctx, resource)
	if err != nil {
		return nil, err
	}
	if !policy.CanView(resource, "alertReason") || !fieldpolicy.CanView(ctx, resource, "alertReason") {
		return nil, inputerror.New(consts.CodeNoPermission, "access.forbidden")
	}
	ctx = fieldpolicy.With(ctx, policy, resource)
	logs = period.Apply(logs, stamp).WhereNot("alert_reason", "")
	if in.AlertReason != "" {
		logs = logs.Where("alert_reason", in.AlertReason)
	}
	if value := strings.TrimSpace(in.Username); value != "" {
		logs = logs.Where(fieldpolicy.KeywordSQL(ctx, "username ILIKE ?"), pgmodel.LikeContains(value))
	}
	if value := strings.TrimSpace(in.Ip); value != "" {
		logs = logs.Where(fieldpolicy.KeywordSQL(ctx, "ip ILIKE ?"), pgmodel.LikeContains(value))
	}
	var out model.LoginAlertOutput
	distinctAccounts := "0"
	if policy.CanView(resource, "accountCount") {
		distinctAccounts = "COUNT(DISTINCT " + account + ")"
	}
	if err := logs.Clone().Fields("COUNT(*) AS total, " + distinctAccounts + " AS account_count, " +
		"COUNT(*) FILTER (WHERE alert_reason='device') AS device_count, " +
		"COUNT(*) FILTER (WHERE alert_reason='location') AS location_count, " +
		"COUNT(*) FILTER (WHERE alert_reason='both') AS both_count").Scan(&out); err != nil {
		return nil, err
	}
	// 统计卡片覆盖所有筛选结果，翻页范围与登录日志一致。三类互斥，前端可直接相加得到精确总数。
	if out.Total > pgmodel.ListTotalCap {
		out.Total = pgmodel.ListTotalCap
		out.TotalCapped = true
	}
	out.Items = []model.LoginAlertItem{}
	if out.Total == 0 {
		return &out, nil
	}
	if err := logs.Fields("id,username,alert_reason,ip,location,"+account+" AS account_id,"+stamp+" AS login_time,"+device).
		OrderDesc(stamp).OrderDesc("id").Page(in.Page, in.PageSize).Scan(&out.Items); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	for i := range out.Items {
		item := &out.Items[i]
		item.Location = i18n.T(ctx, item.Location, nil)
		if member {
			item.Browser, item.Os = ParseLoginUserAgent(item.UserAgent)
		}
	}
	return &out, nil
}
