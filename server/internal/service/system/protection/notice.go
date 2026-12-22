package protection

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	"vogo/internal/service/notification/preference"
	"vogo/internal/service/securityevent"
	"vogo/internal/service/sms"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	passwordReset    = "admin_password_reset_notice"
	contactChanged   = "admin_contact_changed_notice"
	privilegeRemoved = "admin_privilege_removed_notice"
	alertsDisabled   = "admin_alerts_disabled_notice"
	deliveryTimeout  = 30 * time.Second
	// 大角色降权时不按人数启动协程。每批分组投递，全部收件人都处理。
	deliveryWorkers = 4
	// 限制单条 IN 查询的参数数量，不限制本次通知人数。
	recipientBatchSize = 500
)

type recipient struct {
	Id                   int64
	Email, Phone, Locale string
	Preferences          *gjson.Json `json:"notification_preferences"`
}

// wantsDelivery 表示这类提醒要不要发邮件和短信：本人关闭了「账户安全」就只留站内信。两种例外始终发：联系方式变更必须通知
// 旧邮箱和旧手机号，改完之后本人只剩旧地址能收到提醒（docs/vogo/design/2026-12-18-admin-credential-change-protection.md
// 的 R8）；关闭提醒本身是最后一次通知。
func (r recipient) wantsDelivery(kind string) bool {
	return kind == contactChanged || kind == alertsDisabled || preference.Of(r.Preferences).AccountSecurity
}

type change struct {
	email, phone string
	platform     *inbox.SystemText
}

func NotifyResetTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64) error {
	return notifyTx(ctx, tx, tenant, ids, passwordReset, change{})
}

// NotifyPlatformResetTx 保留平台重置时对二次验证和 IP 白名单的说明，不向租户透露平台操作人身份。
func NotifyPlatformResetTx(ctx context.Context, tx gdb.TX, tenant string, id int64, text inbox.SystemText) error {
	return notifyTx(ctx, tx, tenant, []int64{id}, passwordReset, change{platform: &text})
}

// ProtectContactsTx 调用方已锁定目标账号，通知必须在写入新联系方式之前取旧地址。
func ProtectContactsTx(ctx context.Context, tx gdb.TX, tenant string, id int64, oldEmail, oldPhone, email, phone string) error {
	privileged, err := systemguard.IsPrivilegedAccountTx(ctx, tx, tenant, id)
	if err != nil || !privileged {
		return err
	}
	if err = Require(ctx); err != nil {
		return err
	}
	var c change
	if oldEmail != email {
		c.email = maskedChange(email)
	}
	if oldPhone != phone {
		c.phone = maskedChange(phone)
	}
	return notifyTx(ctx, tx, tenant, []int64{id}, contactChanged, c)
}

// ProtectAlertsOffTx 在本人关闭「账户安全」提醒之前调用。管理员账号要先复核动态码，并给登记的邮箱和手机号发最后一次通知：
// 否则盗用会话的人可以先悄悄关掉提醒，之后本人收不到密码被重置、管理权限被移除的邮件和短信。普通账号没有这类提醒，不复核。
func ProtectAlertsOffTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	privileged, err := systemguard.IsPrivilegedAccountTx(ctx, tx, tenant, id)
	if err != nil || !privileged {
		return err
	}
	if err = Require(ctx); err != nil {
		return err
	}
	return notifyTx(ctx, tx, tenant, []int64{id}, alertsDisabled, change{})
}

func maskedChange(value string) string {
	if value == "" {
		return "—"
	}
	return securityevent.Mask(value)
}

func message(ctx context.Context, id int64, kind string, c change, at string) inbox.SystemText {
	if c.platform != nil {
		text := *c.platform
		text.Params = i18n.Merge(text.Params, i18n.Params{"time": at})
		return text
	}
	params := i18n.Params{"actor": bizctx.Username(ctx), "time": at}
	if id == bizctx.UserID(ctx) {
		params["actor"] = i18n.M("inbox.admin_self")
	}
	if params["actor"] == "" {
		params["actor"] = strconv.FormatInt(bizctx.UserID(ctx), 10)
	}
	text := inbox.SystemText{Params: params}
	switch kind {
	case passwordReset:
		text.TitleKey = "inbox.admin_reset_title"
		text.ContentKey = "inbox.admin_reset_body"
	case contactChanged:
		text.TitleKey = "inbox.admin_contact_title"
		text.ContentKey = "inbox.admin_contact_body"
		params["email"], params["phone"] = "", ""
		if c.email != "" {
			params["email"] = i18n.M("inbox.admin_new_email", i18n.Params{"value": c.email})
		}
		if c.phone != "" {
			params["phone"] = i18n.M("inbox.admin_new_phone", i18n.Params{"value": c.phone})
		}
	case privilegeRemoved:
		text.TitleKey = "inbox.admin_removed_title"
		text.ContentKey = "inbox.admin_removed_body"
	case alertsDisabled:
		text.TitleKey = "inbox.admin_alerts_off_title"
		text.ContentKey = "inbox.admin_alerts_off_body"
	}
	return text
}

type delivery struct {
	recipient
	tenant, kind, actor string
	text                inbox.SystemText
}

func notifyTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64, kind string, c change) error {
	if len(ids) == 0 {
		return nil
	}
	at := viewtime.Format(gtime.Now())
	jobs := make([]delivery, 0, len(ids))
	for batch := range slices.Chunk(ids, recipientBatchSize) {
		var recipients []recipient
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id,email,phone,notification_preferences,preferences->'app'->>'locale' AS locale").
			Where(do.AdminUser{TenantId: tenant}).WhereIn("id", batch).OrderAsc("id").Scan(&recipients); err != nil {
			return err
		}
		if len(recipients) != len(batch) {
			return errors.New("管理员通知目标不完整")
		}
		for _, to := range recipients {
			text := message(ctx, to.Id, kind, c, at)
			key := inbox.AccountSecurityPrefix + strconv.FormatInt(snowflake.GenID(), 10)
			if err := inbox.RecordSystemTx(ctx, tx, tenant, "system", key, to.Id, text); err != nil {
				return err
			}
			if !to.wantsDelivery(kind) {
				continue
			}
			actor := bizctx.Username(ctx)
			if c.platform != nil {
				actor = i18n.Text(to.language(), "inbox.admin_platform", nil)
			}
			jobs = append(jobs, delivery{to, tenant, kind, actor, text})
		}
	}
	// 不在后台协程持有请求、密码、事务连接。测试可用替身核对是否在提交后投递。
	send := deliver
	trace := bizctx.TraceID(ctx)
	tenancy.AfterCommit(ctx, func(context.Context) {
		bg := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, TraceID: trace})
		for start := 0; start < min(deliveryWorkers, len(jobs)); start++ {
			go func() {
				for i := start; i < len(jobs); i += deliveryWorkers {
					send(bg, jobs[i])
				}
			}()
		}
	})
	return nil
}

func (r recipient) language() i18n.Lang {
	lang := i18n.Lang(r.Locale)
	if slices.Contains(i18n.Languages, lang) {
		return lang
	}
	return i18n.ZhCN
}

var deliver = sendNotice

func sendNotice(ctx context.Context, d delivery) {
	lang := d.language()
	d.send(ctx, "email-notice", d.Email, func(ctx context.Context, to string) error {
		if !notification.PlatformEmailReady(ctx) {
			return errors.New("邮件服务不可用")
		}
		return notification.SendEmail(ctx, to, i18n.Text(lang, d.text.TitleKey, d.text.Params), i18n.Text(lang, d.text.ContentKey, d.text.Params))
	})
	d.send(ctx, "sms-notice", d.Phone, func(ctx context.Context, to string) error { return sms.SendNotice(ctx, d.tenant, d.kind, to, lang) })
}

func (d delivery) send(ctx context.Context, channel, destination string, send func(context.Context, string) error) {
	to := strings.TrimSpace(destination)
	attempt, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()
	var err error
	if to == "" {
		err = gerror.New("未登记收件地址")
	} else {
		err = send(attempt, to)
	}
	if err != nil {
		g.Log().Warningf(ctx, "账号安全通知未投递 tenant=%s account=%d event=%s channel=%s error=%s", d.tenant, d.Id, d.kind, channel, safelog.DiagnosticError(err))
		securityevent.Record(ctx, "system:user", d.tenant, d.Id, channel, to, d.actor, false)
	}
}
