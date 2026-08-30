package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/utility"
)

type sTenantCron struct{}

var tenantCronService = &sTenantCron{}

// TenantCron 返回租户定时任务服务实例
func TenantCron() *sTenantCron {
	return tenantCronService
}

// CheckExpire 检查并更新租户到期状态
//
// 逻辑：
//  1. 状态为启用（1）且 expire_at <= now → 更新为已过期（3）
//  2. 状态为已过期（3）且 expire_at + grace_days <= now → 更新为停用（2）
func (s *sTenantCron) CheckExpire(ctx context.Context) error {
	now := gtime.Now().Time

	// 1. 启用 → 已过期：expire_at 已过且尚未进入宽限期计算
	res1, err := dao.Tenant.Ctx(ctx).
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).
		WhereNotNull("expire_at").
		Where("expire_at <= ?", now).
		Data(do.Tenant{Status: consts.TenantStatusExpired}).
		Update()
	if err != nil {
		return fmt.Errorf("更新租户到期状态失败: %w", err)
	}
	if n, _ := res1.RowsAffected(); n > 0 {
		g.Log().Infof(ctx, "定时任务[tenant_expire_check]: %d 个租户已标记为过期", n)
	}

	// 2. 已过期 → 停用：expire_at + grace_days 天 <= now
	res2, err := dao.Tenant.Ctx(ctx).
		Where(do.Tenant{Status: consts.TenantStatusExpired}).
		WhereNotNull("expire_at").
		Where("(expire_at + grace_days * INTERVAL '1 day') <= ?", now).
		Data(do.Tenant{Status: consts.TenantStatusDisabled}).
		Update()
	if err != nil {
		return fmt.Errorf("更新租户宽限期状态失败: %w", err)
	}
	if n, _ := res2.RowsAffected(); n > 0 {
		g.Log().Infof(ctx, "定时任务[tenant_expire_check]: %d 个租户宽限期结束，已停用", n)
	}

	return nil
}

// NotifyExpiring 通知即将到期的租户（7 天内）
//
// 查询 status=1 且 expire_at 在未来 7 天内的租户，
// 向其写入 admin_notice 通知记录。
func (s *sTenantCron) NotifyExpiring(ctx context.Context) error {
	now := gtime.Now().Time
	deadline := gtime.Now().AddDate(0, 0, 7).Time

	// 查询即将到期的租户
	var tenants []struct {
		Id   string `json:"id"`
		Name string `json:"name"`
	}
	err := dao.Tenant.Ctx(ctx).
		Fields("id, name").
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).
		WhereNotNull("expire_at").
		Where("expire_at > ?", now).
		Where("expire_at <= ?", deadline).
		Scan(&tenants)
	if err != nil {
		return fmt.Errorf("查询即将到期租户失败: %w", err)
	}

	if len(tenants) == 0 {
		g.Log().Infof(ctx, "定时任务[tenant_expire_notify]: 无即将到期租户")
		return nil
	}

	// 为每个即将到期的租户写入通知
	for _, t := range tenants {
		noticeId := utility.GenID()
		err := Tenant().WithTenantContext(ctx, t.Id, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
				Id:       noticeId,
				TenantId: t.Id,
				Title:    "租户即将到期提醒",
				Content:  fmt.Sprintf("您的租户「%s」将在 7 天内到期，请及时续费以免影响正常使用。", t.Name),
				Type:     1,
				Status:   1,
				Sort:     0,
			}).Insert()
			return err
		})
		if err != nil {
			g.Log().Errorf(ctx, "定时任务[tenant_expire_notify]: 写入租户 %s 通知失败 error=%s", t.Id, safelog.DiagnosticError(err))
			// 单条失败不影响其他租户
			continue
		}
	}

	g.Log().Infof(ctx, "定时任务[tenant_expire_notify]: 已为 %d 个即将到期租户发送通知", len(tenants))
	return nil
}
