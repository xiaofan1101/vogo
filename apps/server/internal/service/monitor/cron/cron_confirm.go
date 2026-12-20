package cron

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

const (
	cronPreviewCount       = 5
	cronPreviewTimeLayout  = "2006-01-02 15:04:05"
	maxCronConfirmRemarkCh = 255
)

// Handlers 返回可以作为调用目标的已注册处理器，按名称排序。
// Handlers 列出租户可以选用的调用目标；平台级函数只对平台租户列出，其他租户选了也无法保存。
func (s *CronEngineService) Handlers(tenantId string) []string {
	names := make(map[string]struct{})
	for name := range builtInCronFuncs() {
		names[name] = struct{}{}
	}
	s.mu.RLock()
	for name := range s.registry {
		names[name] = struct{}{}
	}
	s.mu.RUnlock()
	result := make([]string, 0, len(names))
	for name := range names {
		if validateCronInvocationScope(tenantId, name) == nil {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

// Preview 返回 Cron 表达式接下来的几次触发时间，供编辑时核对；
// 编辑中途的表达式常常不完整，无效时只返回 valid=false，不作为请求错误。
func (s *CronService) Preview(expression string) (times []string, valid bool) {
	times, err := previewCronSchedule(expression, time.Now(), cronPreviewCount)
	if err != nil {
		return []string{}, false
	}
	return times, true
}

func previewCronSchedule(expression string, now time.Time, count int) ([]string, error) {
	schedule, err := cronScheduleParser.Parse(strings.TrimSpace(expression))
	if err != nil {
		return nil, inputerror.Invalid("cron.expression_invalid")
	}
	times := make([]string, 0, count)
	next := now.In(time.Local)
	for range count {
		next = schedule.Next(next)
		if next.IsZero() {
			break
		}
		times = append(times, next.Format(cronPreviewTimeLayout))
	}
	if len(times) == 0 {
		return nil, inputerror.Invalid("cron.expression_no_next_run")
	}
	return times, nil
}

// ConfirmLog 人工确认结果未知的执行；确认失败后可以重试，确认成功后不再重试。
func (s *CronService) ConfirmLog(ctx context.Context, id int64, succeeded bool, remark string) error {
	remark = strings.TrimSpace(remark)
	if remark == "" || len([]rune(remark)) > maxCronConfirmRemarkCh {
		return inputerror.Invalid("cron.confirm_remark_invalid")
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	status := cronFailed
	if succeeded {
		status = cronSucceeded
	}
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			Id     int64 `json:"id"`
			Status int   `json:"status"`
		}
		if err := dao.SysCronLog.Ctx(ctx).TX(tx).Where(do.SysCronLog{TenantId: tenant, Id: id}).Fields("id,status").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return inputerror.Invalid("cron.log_not_found")
		}
		if row.Status != cronUnknown {
			return inputerror.Invalid("cron.confirm_only_unknown")
		}
		_, err := dao.SysCronLog.Ctx(ctx).TX(tx).Where(do.SysCronLog{TenantId: tenant, Id: id, Status: cronUnknown}).Data(do.SysCronLog{
			Status: status, ConfirmedBy: bizctx.UserID(ctx), ConfirmedAt: gtime.Now(), ConfirmRemark: remark,
		}).Update()
		return err
	})
}

func (s *CronService) BatchConfirmLog(ctx context.Context, ids []int64, succeeded bool, remark string) error {
	return tenancy.Service().Batch(ctx, ids, func(ctx context.Context, id int64) error { return s.ConfirmLog(ctx, id, succeeded, remark) })
}
