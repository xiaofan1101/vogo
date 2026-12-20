package tenant

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/service/notification/inbox"
)

type TenantCronService struct {
	noticeSvc *notificationservice.NoticeService
}

func NewTenantCronService() *TenantCronService {
	return &TenantCronService{
		noticeSvc: notificationservice.NewNoticeService(),
	}
}

// CheckExpire 检查并更新租户到期状态
//
// 逻辑：
//  1. 状态为启用（1）且 expire_at <= now → 更新为已过期（3）
//  2. 状态为已过期（3）且 expire_at + grace_days <= now → 更新为停用（2）
func (s *TenantCronService) CheckExpire(ctx context.Context) error {
	now := gtime.Now().Time

	// 1. 启用 → 已过期：expire_at 已过且尚未进入宽限期计算
	// 平台租户没有到期时间（数据库约束 chk_tenant_platform），这里再显式排除一次。
	res1, err := pgmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).
		WhereNot("id", consts.DefaultTenantId).
		WhereNotNull("expire_at").
		Where("expire_at <= ?", now).
		Data(do.Tenant{Status: consts.TenantStatusExpired}).
		Update()
	if err != nil {
		return inputerror.Wrap(err, "tenant.expire_status_update_failed")
	}
	if n, _ := res1.RowsAffected(); n > 0 {
		g.Log().Infof(ctx, "定时任务[tenant_expire_check]: %d 个租户已标记为过期", n)
	}

	// 2. 已过期 → 停用：expire_at + grace_days 天 <= now
	res2, err := pgmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Status: consts.TenantStatusExpired}).
		WhereNot("id", consts.DefaultTenantId).
		WhereNotNull("expire_at").
		Where("(expire_at + grace_days * INTERVAL '1 day') <= ?", now).
		Data(do.Tenant{Status: consts.TenantStatusDisabled}).
		Update()
	if err != nil {
		return inputerror.Wrap(err, "tenant.grace_status_update_failed")
	}
	if n, _ := res2.RowsAffected(); n > 0 {
		g.Log().Infof(ctx, "定时任务[tenant_expire_check]: %d 个租户宽限期结束，已停用", n)
	}

	return nil
}

// NotifyExpiring checks the current seven-day reminder stage. A distinct expiry
// and recipient identify an event; retries reuse the inbox's durable source key.
func (s *TenantCronService) NotifyExpiring(ctx context.Context) error {
	now := time.Now().UTC()
	deadline := now.AddDate(0, 0, 7)
	cursor := ""
	processed, failed := 0, 0
	for {
		var tenants []expiryReminderTenant
		err := pgmodel.Public(ctx, dao.Tenant).Fields("id,name,expire_at").Where(do.Tenant{Status: consts.TenantStatusEnabled}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).WhereGT("id", cursor).WhereGT("expire_at", now).WhereLTE("expire_at", deadline).Order("id").Limit(100).Scan(&tenants)
		if err != nil {
			return inputerror.Wrap(err, "tenant.expiring_query_failed")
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
		// 报错写进定时任务日志，按编码创建，日志页按查看人的语言渲染；各租户的具体原因见上面的服务端日志。
		return inputerror.Internal("tenant.expiry_reminder_failed", i18n.Params{"count": failed})
	}
	return nil
}

type expiryReminderTenant struct {
	Id       string      `json:"id"`
	Name     string      `json:"name"`
	ExpireAt *gtime.Time `json:"expire_at"`
}

func (s *TenantCronService) notifyExpiringTenant(ctx context.Context, tenant expiryReminderTenant, now, deadline time.Time) (bool, error) {
	handled := false
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant.Id})
	message := newExpiryReminderMessage(tenant)
	var firstDelivered []expiryReminderContact
	err := tenancy.Service().WithTenantContext(ctx, tenant.Id, func(ctx context.Context, tx gdb.TX) error {
		// Renewal or disablement between discovery and delivery cancels this snapshot.
		current, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: tenant.Id, Status: consts.TenantStatusEnabled, ExpireAt: tenant.ExpireAt}).WhereGT("expire_at", now).WhereLTE("expire_at", deadline).Lock(gdb.LockForShare).One()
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
		var recipients []expiryReminderContact
		if err = inbox.ActiveBuiltinRoleUsers(ctx, tx, tenant.Id, codes, now).
			Fields("u.id, u.email, u.phone, u.notification_preferences").Scan(&recipients); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if len(recipients) == 0 {
			return gerror.New("租户没有可用的管理员接收人")
		}
		firstDelivered = firstDelivered[:0]
		for _, user := range recipients {
			key := fmt.Sprintf("tenant-expiry:7d:%s:%d", tenant.ExpireAt.Time.UTC().Format(time.RFC3339Nano), user.Id)
			created, err := s.noticeSvc.RecordSystemInboxOnce(ctx, tenant.Id, "system", key, user.Id, message.Notice)
			if err != nil {
				return err
			}
			// 只有第一次写入站内信的接收人才发邮件和短信；重试和并发执行遇到已有站内信时不重复发送。
			if created {
				firstDelivered = append(firstDelivered, user)
			}
		}
		handled = true
		return nil
	})
	if err != nil {
		return false, err
	}
	dispatchExpiryReminder(ctx, tenant.Id, message, firstDelivered)
	return handled, nil
}

// newExpiryReminderMessage 生成到期提醒的标题和正文，站内信、邮件、短信共用；时间统一按 UTC 显示。
func newExpiryReminderMessage(tenant expiryReminderTenant) expiryReminderMessage {
	expireAt := tenant.ExpireAt.Time.UTC()
	expireText := expireAt.Format("2006-01-02 15:04 UTC")
	return expiryReminderMessage{
		TenantName: tenant.Name,
		ExpireAt:   expireAt,
		ExpireText: expireText,
		Notice:     expiryReminderNotice(tenant.Name, expireText),
	}
}
