package openapi

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
)

const (
	// reviewNotifyLimit 是一次申请最多通知多少个有审批权限的人。
	reviewNotifyLimit = 50
	// mailSendTimeout 是后台发一封通知邮件最多等多久。
	mailSendTimeout = 30 * time.Second
	// expiryNotifyBatch 是到期提醒每个租户每次最多处理多少把 Token。
	expiryNotifyBatch = 500
	// expiryRemind30、expiryRemind7 是到期前多少天发提醒。
	expiryRemind30 = 30
	// 轮换时旧 Token 直接记成 expiryRemind7，之后不再提醒（见 rotateTokenTx）。
	expiryRemind7 = 7
)

// reviewersTx 是本租户此刻能审批应用的后台账号：审批按钮的有效授权与鉴权用同一个口径（角色、上级菜单、有效期），账号本身启用且在有效期内。
func reviewersTx(ctx context.Context, tx gdb.TX, tenant string) ([]int64, error) {
	holders, err := systemaccess.UsersWithRolesOrButtonsTx(ctx, tx, tenant, []string{consts.RoleCodePlatformSuperAdmin}, []string{"open-api:app:review"})
	if err != nil || len(holders) == 0 {
		return nil, err
	}
	ids, err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id").Where(do.AdminUser{TenantId: tenant, Status: consts.StatusEnabled}).WhereIn("id", holders).
		Where("(valid_from IS NULL OR valid_from <= now())").Where("(valid_until IS NULL OR valid_until >= now())").
		OrderAsc("id").Limit(reviewNotifyLimit).Array()
	return gconv.Int64s(ids), err
}

// notifyReviewersTx 有新的应用申请或授权申请时，给有审批权限的人各写一条站内信（同一次申请只写一次）。
func notifyReviewersTx(ctx context.Context, tx gdb.TX, tenant string, app entity.OpenApiApp, at time.Time) error {
	reviewers, err := reviewersTx(ctx, tx, tenant)
	if err != nil {
		return err
	}
	text := notificationinbox.SystemText{TitleKey: "openapi.inbox_review_title", ContentKey: "openapi.inbox_review_content", Params: i18n.Params{"app": app.Name}}
	for _, user := range reviewers {
		key := "open-api-review:" + strconv.FormatInt(app.Id, 10) + ":" + strconv.FormatInt(at.UnixNano(), 10) + ":" + strconv.FormatInt(user, 10)
		if err := notificationinbox.RecordSystemTx(ctx, tx, tenant, "system", key, user, text); err != nil {
			return err
		}
	}
	return nil
}

// mailAfterCommit 事务提交后在后台发一封邮件（事务里不调外部服务）；平台邮件服务没配置或收件人为空时不发。
// 收件人不是请求人，标题和正文用默认语言。
func mailAfterCommit(ctx context.Context, receiver, subjectKey, contentKey string, params i18n.Params) {
	if receiver == "" {
		return
	}
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		detached := context.WithoutCancel(ctx)
		go func() {
			sendCtx, cancel := context.WithTimeout(detached, mailSendTimeout)
			defer cancel()
			if err := sendMail(sendCtx, receiver, subjectKey, contentKey, params); err != nil {
				g.Log().Warningf(sendCtx, "开放接口通知邮件发送失败 subject=%s error=%s", subjectKey, safelog.DiagnosticError(err))
			}
		}()
	})
}

// sendMail 发一封通知邮件；平台邮件服务没配置时什么都不做。测试可替换。
var sendMail = func(ctx context.Context, receiver, subjectKey, contentKey string, params i18n.Params) error {
	if !notification.PlatformEmailReady(ctx) {
		return nil
	}
	return notification.SendEmail(ctx, receiver, i18n.Text(i18n.Default, subjectKey, params), i18n.Text(i18n.Default, contentKey, params))
}

// developerEmailTx 是开发者会员的邮箱（开发者资料要求邮箱已验证）。
func developerEmailTx(ctx context.Context, tx gdb.TX, tenant string, developerID int64) (string, error) {
	info, err := developerInfoTx(ctx, tx, tenant, developerID)
	if err != nil || info == nil {
		return "", err
	}
	return info.ContactEmail, nil
}

// NotifyExpiringTokensCron 是每天的 Token 到期提醒：到期前 30 天、7 天各发一封邮件，每档每把 Token 只发一次。
// 开发者应用发给开发者的会员邮箱，自有应用发给负责人邮箱；平台邮件服务没配置时不发也不记，配置好后下一轮补发。
func NotifyExpiringTokensCron(ctx context.Context) error {
	if !notification.PlatformEmailReady(ctx) {
		return nil
	}
	scopes, err := tenancy.ListWritableTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if err := notifyTenantExpiringTokens(ctx, scope.Id); err != nil {
			g.Log().Warningf(ctx, "开放接口 Token 到期提醒失败 tenant=%s error=%s", scope.Id, safelog.DiagnosticError(err))
		}
	}
	return nil
}

type expiringToken struct {
	entity.OpenApiToken
	threshold int
	receiver  string
	appName   string
}

func notifyTenantExpiringTokens(ctx context.Context, tenant string) error {
	var due []expiringToken
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		due, err = expiringTokensTx(ctx, tx, tenant, time.Now())
		return err
	})
	if err != nil {
		return err
	}
	for _, token := range due {
		params := i18n.Params{"app": token.appName, "token": token.Name, "days": token.threshold, "expiresAt": token.ExpiresAt.Time.UTC().Format(time.RFC3339)}
		if err := sendMail(ctx, token.receiver, "openapi.mail_expiry_subject", "openapi.mail_expiry_content", params); err != nil {
			g.Log().Warningf(ctx, "开放接口 Token 到期提醒邮件发送失败 tenant=%s token=%d error=%s", tenant, token.Id, safelog.DiagnosticError(err))
			continue
		}
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Unscoped().Where(do.OpenApiToken{TenantId: tenant, Id: token.Id}).Data(do.OpenApiToken{ExpiryReminded: token.threshold}).Update()
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// expiringTokensTx 找出该发提醒的 Token：启用、30 天内到期、这一档还没发过，并带上收件人和应用名。这一档发过的在查询里就去掉，
// 不占每次处理的名额。
func expiringTokensTx(ctx context.Context, tx gdb.TX, tenant string, now time.Time) ([]expiringToken, error) {
	rows := []entity.OpenApiToken{}
	remind7Until := now.AddDate(0, 0, expiryRemind7)
	if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("id,app_id,name,expires_at,expiry_reminded").Where(do.OpenApiToken{TenantId: tenant, Status: 1}).
		WhereGT("expires_at", now).WhereLTE("expires_at", now.AddDate(0, 0, expiryRemind30)).WhereNot("expiry_reminded", expiryRemind7).
		Where("(expiry_reminded = 0 OR expires_at <= ?)", remind7Until).
		OrderAsc("expires_at").Limit(expiryNotifyBatch).Scan(&rows); err != nil {
		return nil, err
	}
	out := []expiringToken{}
	apps := map[int64]entity.OpenApiApp{}
	for _, row := range rows {
		threshold := expiryRemind30
		if !row.ExpiresAt.Time.After(remind7Until) {
			threshold = expiryRemind7
		}
		app, ok := apps[row.AppId]
		if !ok {
			if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields("id,name,owner_type,developer_id,contact_email").Where(do.OpenApiApp{TenantId: tenant, Id: row.AppId}).Scan(&app); err != nil {
				return nil, err
			}
			apps[row.AppId] = app
		}
		receiver := app.ContactEmail
		if app.OwnerType == AppOwnerDeveloper {
			email, err := developerEmailTx(ctx, tx, tenant, app.DeveloperId)
			if err != nil {
				return nil, err
			}
			receiver = email
		}
		if receiver == "" {
			continue
		}
		out = append(out, expiringToken{OpenApiToken: row, threshold: threshold, receiver: receiver, appName: app.Name})
	}
	return out, nil
}
