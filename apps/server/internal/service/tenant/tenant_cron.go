package tenant

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/tenancy"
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
	// 平台租户没有到期时间（数据库约束 chk_tenant_platform），这里再显式排除一次。
	res1, err := dbmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).
		WhereNot("id", consts.DefaultTenantId).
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
	res2, err := dbmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Status: consts.TenantStatusExpired}).
		WhereNot("id", consts.DefaultTenantId).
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

// NotifyExpiring checks the current seven-day reminder stage. A distinct expiry
// and recipient identify an event; retries reuse the inbox's durable source key.
func (s *sTenantCron) NotifyExpiring(ctx context.Context) error {
	now := time.Now().UTC()
	deadline := now.AddDate(0, 0, 7)
	cursor := ""
	processed, failed := 0, 0
	for {
		var tenants []expiryReminderTenant
		err := dbmodel.Public(ctx, dao.Tenant).Fields("id,name,expire_at").Where(do.Tenant{Status: consts.TenantStatusEnabled}).WhereGT("id", cursor).WhereGT("expire_at", now).WhereLTE("expire_at", deadline).Order("id").Limit(100).Scan(&tenants)
		if err != nil {
			return fmt.Errorf("查询即将到期租户失败: %w", err)
		}
		if len(tenants) == 0 {
			break
		}
		cursor = tenants[len(tenants)-1].Id
		for _, tenant := range tenants {
			handled, err := s.notifyExpiringTenant(ctx, tenant, now, deadline)
			if err != nil {
				failed++
				g.Log().Errorf(ctx, "定时任务[tenant_expire_notify]: 租户 %s 提醒失败 error=%s", tenant.Id, safelog.DiagnosticError(err))
				continue
			}
			if handled {
				processed++
			}
		}
	}
	g.Log().Infof(ctx, "定时任务[tenant_expire_notify]: 已处理 %d 个租户，失败 %d 个（重复事件不重复投递）", processed, failed)
	if failed > 0 {
		return fmt.Errorf("到期提醒处理失败：%d 个租户", failed)
	}
	return nil
}

type expiryReminderTenant struct {
	Id       string      `json:"id"`
	Name     string      `json:"name"`
	ExpireAt *gtime.Time `json:"expire_at"`
}

func (s *sTenantCron) notifyExpiringTenant(ctx context.Context, tenant expiryReminderTenant, now, deadline time.Time) (bool, error) {
	handled := false
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant.Id})
	err := tenancy.Service().WithTenantContext(ctx, tenant.Id, func(ctx context.Context, tx gdb.TX) error {
		// Renewal or disablement between discovery and delivery cancels this snapshot.
		current, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: tenant.Id, Status: consts.TenantStatusEnabled, ExpireAt: tenant.ExpireAt}).WhereGT("expire_at", now).WhereLTE("expire_at", deadline).Lock(gdb.LockForShare).One()
		if err != nil {
			return err
		}
		if current.IsEmpty() {
			return nil
		}
		codes := []string{consts.RoleCodeTenantAdmin}
		if tenant.Id == consts.DefaultTenantId {
			codes = []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin}
		}
		recipients, err := dao.AdminUser.Ctx(ctx).TX(tx).As("u").Distinct().Fields("u.id").
			InnerJoin("admin_user_role ur", "ur.tenant_id=u.tenant_id AND ur.user_id=u.id AND ur.deleted_at IS NULL").
			InnerJoin("admin_role r", "r.tenant_id=ur.tenant_id AND r.id=ur.role_id AND r.deleted_at IS NULL").
			Where("u.tenant_id", tenant.Id).Where("u.status", 1).Where("r.status", 1).Where("r.is_builtin", true).WhereIn("r.code", codes).
			Where("(u.valid_from IS NULL OR u.valid_from <= ?)", now).Where("(u.valid_until IS NULL OR u.valid_until > ?)", now).
			Where("(r.valid_from IS NULL OR r.valid_from <= ?)", now).Where("(r.valid_until IS NULL OR r.valid_until > ?)", now).Order("u.id").Array()
		if err != nil {
			return err
		}
		if len(recipients) == 0 {
			return fmt.Errorf("租户没有可用的管理员接收人")
		}
		for _, user := range recipients {
			key := fmt.Sprintf("tenant-expiry:7d:%s:%d", tenant.ExpireAt.Time.UTC().Format(time.RFC3339Nano), user.Int64())
			title := "租户即将到期提醒"
			content := fmt.Sprintf("您的租户「%s」将于 %s 到期，请及时续费以免影响正常使用。", tenant.Name, tenant.ExpireAt.Time.UTC().Format("2006-01-02 15:04 UTC"))
			if err = notificationservice.Notice().RecordSystemInbox(ctx, tenant.Id, "system", key, user.Int64(), title, content); err != nil {
				return err
			}
		}
		handled = true
		return nil
	})
	return handled, err
}
