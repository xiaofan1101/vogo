package accountsecurity

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	memberservice "vogo/internal/service/member"
	"vogo/internal/service/passwordreset"
	"vogo/internal/service/securityevent"
	smsservice "vogo/internal/service/sms"
	systemaccess "vogo/internal/service/system/access"
	systemauth "vogo/internal/service/system/auth"
)

const (
	phoneVerificationTemplate = "phone_verification"
	// 同一操作人 10 分钟内最多代发 100 封找回、验证或邀请，批量最多 100 个账号，正好发完一批。
	operatorSendLimit  = 100
	operatorSendWindow = 10 * time.Minute
	// 单次外部投递（邮件、短信）的超时。
	sendTimeout = 30 * time.Second
)

// RecordCompleted 将已有密码、锁定和二次验证入口的成功操作一并呈现在账号历史中。
// 请求事务回滚时不生成摘要。持久审计仍由操作日志中间件负责。
func RecordCompleted(ctx context.Context, member bool, action string, ids ...int64) {
	tenant := bizctx.TenantID(ctx)
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		for _, id := range ids {
			securityevent.Record(ctx, realm(member), tenant, id, action, "", bizctx.Username(ctx), true)
		}
	})
}

type delivery struct {
	target
	action, channel, destination string
	subject                      passwordreset.Subject
	revoke                       []passwordreset.Subject
}

// signInAllowed 表示账号当前能登录：启用、在有效期内且没有被手动锁定。
func (a target) signInAllowed() bool {
	return a.active && (a.locked == nil || !a.locked.After(gtime.Now()))
}

func (a target) invitable() bool {
	return a.first && a.local && a.email != "" && a.signInAllowed()
}

// resetSubject 与本人在找回页申请的验证码落在同一个凭证上，后台代发的码本人能用，撤销也能撤掉本人申请的码。
func (a target) resetSubject(sms bool) (passwordreset.Subject, error) {
	if !a.member {
		return systemauth.AdminPasswordResetSubject(a.tenant, a.username), nil
	}
	if sms {
		return memberservice.PasswordResetSubject(a.tenant, passwordreset.ChannelSMS, a.phone, "")
	}
	return memberservice.PasswordResetSubject(a.tenant, passwordreset.ChannelEmail, "", a.username)
}
func contactSubject(tenant string, id int64, channel, receiver string) passwordreset.Subject {
	return passwordreset.Subject{Realm: "admin_verify_" + channel, TenantID: tenant, Account: strconv.FormatInt(id, 10), Target: receiver}
}

// prepareTx 不接受收件地址。主动找回只能发给已验证的地址。邀请仅限从未登录的本地账号。
func (a target) prepareTx(ctx context.Context, tx gdb.TX, action string) (delivery, error) {
	d := delivery{target: a, action: action}
	if action == "notify" || strings.HasPrefix(action, "assist-") {
		// 提醒只发站内信，账号登录不了就看不到。
		if !a.member && action != "notify" || !a.signInAllowed() {
			return d, invalid()
		}
		if action == "assist-password" && a.local {
			return d, invalid()
		}
		return d, nil
	}
	if a.member && (action == "reset-sms" || action == "cancel-reset") {
		var summary model.AccountSecurity
		phone, err := memberservice.SecurityBindingsTx(ctx, tx, a.tenant, a.id, true, &summary)
		if err != nil {
			return d, err
		}
		a.phone = phone
		a.verifiedPhone = summary.PhoneVerified
	}
	invitation := passwordreset.Invitation(a.tenant, a.id, a.email, a.member)
	switch action {
	case "cancel-invite":
		d.revoke = []passwordreset.Subject{invitation}
		return d, nil
	case "cancel-reset":
		subject, err := a.resetSubject(false)
		if err != nil {
			return d, err
		}
		d.revoke = []passwordreset.Subject{subject}
		if a.member && a.phone != "" {
			if subject, err = a.resetSubject(true); err != nil {
				return d, err
			}
			d.revoke = append(d.revoke, subject)
		}
		return d, nil
	}
	if !a.active || !a.local && !a.member {
		return d, invalid()
	}
	fp, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, a.tenant, bizctx.UserID(ctx))
	if err != nil {
		return d, err
	}
	sms := action == "reset-sms" || action == "verify-phone"
	field := "email"
	d.channel, d.destination = "email", a.email
	if sms {
		field = "phone"
		d.channel, d.destination = "sms", a.phone
	}
	if !fp.CanView(realm(a.member), field) {
		return d, denied()
	}
	if d.destination == "" {
		return d, invalid()
	}
	switch action {
	case "invite":
		if !a.invitable() {
			return d, invalid()
		}
		d.subject = invitation
	case "reset-email", "reset-sms":
		if !a.local || sms && !a.verifiedPhone || !sms && !a.verifiedEmail {
			return d, invalid()
		}
		if d.subject, err = a.resetSubject(sms); err != nil {
			return d, err
		}
	case "verify-email", "verify-phone":
		if sms && (a.member || a.verifiedPhone) || !sms && a.verifiedEmail {
			return d, invalid()
		}
		d.subject = contactSubject(a.tenant, a.id, d.channel, d.destination)
		if a.member {
			d.subject.Realm = passwordreset.RealmMemberEmail
		}
	default:
		return d, denied()
	}
	return d, nil
}

func deliveryError(err error) error {
	if errors.Is(err, passwordreset.ErrTooFrequent) {
		return inputerror.Invalid("common.too_frequent")
	}
	return inputerror.Invalid("auth.reset_unavailable")
}
func (d delivery) send(ctx context.Context) (err error) {
	defer func() {
		securityevent.Record(ctx, realm(d.member), d.tenant, d.id, d.action, d.destination, bizctx.Username(ctx), err == nil)
	}()
	for _, sub := range d.revoke {
		if err = passwordreset.Cancel(ctx, sub); err != nil {
			return deliveryError(err)
		}
	}
	if d.destination == "" {
		return nil
	}
	if err = passwordreset.LimitIP(ctx, "security-operator", strconv.FormatInt(bizctx.UserID(ctx), 10), operatorSendLimit, operatorSendWindow); err != nil {
		return deliveryError(err)
	}
	options := passwordreset.ChannelOptions(ctx, d.tenant)
	if d.action == "verify-phone" {
		options.SMS, err = smsservice.VerificationCodeSMSReady(ctx, d.tenant, phoneVerificationTemplate)
	}
	if err != nil || d.channel == "sms" && !options.SMS || d.channel == "email" && !options.Email {
		return deliveryError(err)
	}
	if err = passwordreset.Reserve(ctx, d.subject); err != nil {
		return deliveryError(err)
	}
	code, e := passwordreset.Issue(ctx, d.subject, d.id)
	if e != nil {
		return deliveryError(e)
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if d.action == "verify-phone" {
		err = smsservice.SendVerificationCode(sendCtx, d.tenant, "verifyphone", phoneVerificationTemplate, d.destination, code)
	} else {
		err = passwordreset.Send(sendCtx, passwordreset.Delivery{Realm: d.subject.Realm, TenantID: d.tenant, Channel: d.channel, Receiver: d.destination, Code: code})
	}
	if err != nil {
		return deliveryError(err)
	}
	return nil
}

// ConfirmContact 只有本人可以提交新联系方式收到的验证码。锁定用户后用当前地址复核。
func ConfirmContact(ctx context.Context, channel, code, password string) error {
	if err := authSvc.UnlockScreen(ctx, password); err != nil {
		return err
	}
	tenant, id := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var u entity.AdminUser
		where := do.AdminUser{TenantId: tenant, Id: id}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id,email,phone").Where(where).LockUpdate().Scan(&u); err != nil {
			return err
		}
		dest := u.Email
		data := do.AdminUser{EmailVerifiedAt: gtime.Now()}
		if channel == "sms" {
			dest = u.Phone
			data = do.AdminUser{PhoneVerifiedAt: gtime.Now()}
		} else if channel != "email" {
			return invalid()
		}
		if dest == "" {
			return invalid()
		}
		sub := contactSubject(tenant, id, channel, dest)
		if passwordreset.Verify(ctx, sub, id, code) != nil || passwordreset.Consume(ctx, sub, id, code) != nil {
			return inputerror.Invalid("auth.reset_code_invalid")
		}
		return pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(where).Data(data).Update())
	})
}

var authSvc = systemauth.New()
