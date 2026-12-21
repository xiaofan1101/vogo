package cron

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/dashboard"
	monitorservice "vogo/internal/service/monitor"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
)

// telemetryRetentionKey 是一分钟聚合桶的保留天数配置（默认 30 天，同运维历史数据清理）：按天汇总不算已开始被删的日子。
const (
	telemetryRetentionKey         = "monitor.telemetryRetentionDays"
	telemetryRetentionDefaultDays = 30
)

// statSummaryRefresh 是每小时的「统计汇总刷新」：逐个可写的租户补算请求统计（monitor_request_daily）和后台登录次数
// （sys_login_daily）的按天汇总，再按附件表核对附件用量（sys_attachment_usage）。一个租户失败不影响其余租户，最后汇总报错。
func statSummaryRefresh(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	now := time.Now()
	var errs []error
	for _, scope := range scopes {
		if err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			days := systemconfig.RetentionDays(telemetryRetentionKey,
				configSvc.RuntimeIntForTenantTx(ctx, tx, scope.Id, telemetryRetentionKey, telemetryRetentionDefaultDays), telemetryRetentionDefaultDays)
			if err := monitorservice.RefreshRequestDailyTx(ctx, tx, scope.Id, now, days); err != nil {
				return err
			}
			return dashboard.RefreshLoginDailyTx(ctx, tx, scope.Id)
		}); err != nil {
			g.Log().Warningf(ctx, "按天汇总统计失败 tenant=%s error=%s", scope.Id, safelog.DiagnosticError(err))
			errs = append(errs, err)
		}
		if _, err := systemattachment.ReconcileAttachmentUsage(ctx, scope.Id); err != nil {
			g.Log().Warningf(ctx, "核对附件用量失败 tenant=%s error=%s", scope.Id, safelog.DiagnosticError(err))
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
