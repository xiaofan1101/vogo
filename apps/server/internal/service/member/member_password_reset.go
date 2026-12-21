package member

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/captcha"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/passwordreset"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/passwordcheck"
)

// 会员找回密码按来源 IP 段的限额：账号级的 60 秒 / 24 小时限额之外，再挡住同一来源轮换号码批量发送或猜测。
const (
	memberPasswordResetSendIPLimit  = 20
	memberPasswordResetResetIPLimit = 30
	memberPasswordResetIPWindow     = 10 * time.Minute
)

var memberPasswordResetCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

// memberPasswordResetDeliver 投递验证码；测试替换为同步记录，生产在后台发送。
var memberPasswordResetDeliver = passwordreset.Deliver

// memberPasswordResetAccount 是找回密码需要的会员字段；IdentityId 是短信找回时命中的手机号身份。
type memberPasswordResetAccount struct {
	Id                int64       `json:"id"`
	ValidFrom         *gtime.Time `json:"valid_from"`
	ValidUntil        *gtime.Time `json:"valid_until"`
	LastLoginAt       *gtime.Time `json:"last_login_at"`
	LockedUntil       *gtime.Time `json:"locked_until"`
	Password          string      `json:"password"`
	Email             string      `json:"email"`
	EmailVerified     bool        `json:"email_verified"`
	Status            int         `json:"status"`
	LocalLoginEnabled bool        `json:"local_login_enabled"`
	IdentityId        int64       `json:"-"`
}

// eligible 判断会员能否找回密码：启用且允许账号密码登录。
func (a memberPasswordResetAccount) eligible() bool {
	now := gtime.Now()
	return a.Id > 0 && a.Status == consts.StatusEnabled && a.LocalLoginEnabled && (a.ValidFrom == nil || !a.ValidFrom.After(now)) && (a.ValidUntil == nil || a.ValidUntil.After(now))
}

// memberPasswordResetTarget 是一次找回密码针对的账号标识：短信是 E.164 手机号，邮件是会员账号。
type memberPasswordResetTarget struct {
	tenant  string
	channel string
	phone   string
	account string
}

func (t memberPasswordResetTarget) subject() passwordreset.Subject {
	identifier := t.account
	if t.channel == passwordreset.ChannelSMS {
		identifier = t.phone
	}
	return passwordreset.Subject{Realm: passwordreset.RealmMember, TenantID: t.tenant, Account: t.channel + ":" + identifier}
}

// receiver 返回验证码的收件地址：短信发到提交的手机号，邮件只发到会员已验证的邮箱；邮箱未验证时返回空，
// 与账号不存在的处理相同。
func (t memberPasswordResetTarget) receiver(account memberPasswordResetAccount) string {
	if t.channel == passwordreset.ChannelSMS {
		return t.phone
	}
	if !account.EmailVerified {
		return ""
	}
	return strings.TrimSpace(account.Email)
}

// memberPasswordResetError 把验证码引擎的错误换成门户使用的错误码。
func memberPasswordResetError(err error) error {
	switch {
	case errors.Is(err, passwordreset.ErrTooFrequent):
		return memberAuthError("member_auth.auth_rate_limited")
	case errors.Is(err, passwordreset.ErrInvalidCode):
		return memberAuthError("member_auth.password_reset_code_invalid")
	case errors.Is(err, passwordreset.ErrUnavailable):
		return memberAuthError("member_auth.member_auth_unavailable")
	}
	return err
}

// memberPasswordResetSite 与会员登录一致：按请求的租户 ID 和域名解析租户，并确认会员服务可用。
func memberPasswordResetSite(ctx context.Context, tenantID, host string) (string, error) {
	site, err := tenantRuntimeSvc.PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: tenantID, Host: host})
	if err != nil {
		return "", err
	}
	if err := ensureMemberTenantUsable(ctx, site.TenantId); err != nil {
		return "", err
	}
	return site.TenantId, nil
}

// newMemberPasswordResetTarget 规范化找回方式和账号标识。
func newMemberPasswordResetTarget(tenant, channel, phone, username string) (memberPasswordResetTarget, error) {
	target := memberPasswordResetTarget{tenant: tenant, channel: channel}
	switch channel {
	case passwordreset.ChannelSMS:
		normalized, err := normalizeMemberPhone(phone)
		if err != nil {
			return target, err
		}
		target.phone = normalized
	case passwordreset.ChannelEmail:
		target.account = normalizeMemberIdentity(username)
		if target.account == "" {
			return target, inputerror.Invalid("member.reset_account_required")
		}
	default:
		return target, inputerror.Invalid("auth.reset_channel_invalid")
	}
	return target, nil
}

// findMemberPasswordResetAccountTx 按找回方式查找会员：短信经手机号身份（仅 active、没释放的）找到会员，邮件按会员账号查找。
func findMemberPasswordResetAccountTx(ctx context.Context, tx gdb.TX, target memberPasswordResetTarget, lock bool) (memberPasswordResetAccount, error) {
	var account memberPasswordResetAccount
	memberQuery := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id, password,last_login_at,locked_until,valid_from,valid_until,email, email_verified_at IS NOT NULL AS email_verified, status, local_login_enabled")
	if target.channel == passwordreset.ChannelSMS {
		phoneHash, err := memberPhoneHash(ctx, target.tenant, target.phone)
		if err != nil {
			return account, err
		}
		var identity struct {
			Id       int64 `json:"id"`
			MemberId int64 `json:"member_id"`
		}
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Fields("id, member_id").
			Where(do.TenantMemberPhoneIdentity{TenantId: target.tenant, PhoneHash: phoneHash, Status: "active"}).WhereNull("released_at").
			Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return account, err
		}
		if identity.MemberId == 0 {
			return account, nil
		}
		memberQuery = memberQuery.Where(do.TenantMember{TenantId: target.tenant, Id: identity.MemberId})
		account.IdentityId = identity.Id
	} else {
		memberQuery = memberQuery.Where(do.TenantMember{TenantId: target.tenant, Username: target.account})
	}
	if lock {
		memberQuery = memberQuery.LockUpdate()
	}
	identityID := account.IdentityId
	if err := memberQuery.Scan(&account); err != nil && !pgmodel.IsNoRows(err) {
		return account, err
	}
	account.IdentityId = identityID
	return account, nil
}

func findMemberPasswordResetAccount(ctx context.Context, target memberPasswordResetTarget) (memberPasswordResetAccount, error) {
	var account memberPasswordResetAccount
	err := tenancy.WithTenantContext(ctx, target.tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		account, err = findMemberPasswordResetAccountTx(ctx, tx, target, false)
		return err
	})
	return account, err
}

// PasswordResetOptions 返回会员可用的找回方式，只反映通道是否配置好。
func (s *MemberService) PasswordResetOptions(ctx context.Context, tenantID, host string) (*model.PasswordResetOptionsOutput, error) {
	tenant, err := memberPasswordResetSite(ctx, tenantID, host)
	if err != nil {
		return nil, err
	}
	options := passwordreset.ChannelOptions(ctx, tenant)
	return &model.PasswordResetOptionsOutput{Email: options.Email, SMS: options.SMS}, nil
}

// verifyMemberPasswordResetCaptcha 校验发送找回密码验证码前的图形验证码，测试可替换。
// 发送验证码总是要求图形验证码：每次发送都可能产生一封邮件或一条付费短信。
var verifyMemberPasswordResetCaptcha = captcha.Verify

// SendPasswordResetCode 是会员找回密码第一步。无论会员是否存在、是否停用、是否绑定邮箱、邮箱是否已验证，返回都相同；
// 只有会员可以找回且绑定了该方式（邮件要求邮箱已验证）时才真正签发并投递验证码。
func (s *MemberService) SendPasswordResetCode(ctx context.Context, in model.MemberPasswordResetSendInput) (*model.PasswordResetSendOutput, error) {
	tenant, err := memberPasswordResetSite(ctx, in.TenantID, in.Host)
	if err != nil {
		return nil, err
	}
	target, err := newMemberPasswordResetTarget(tenant, in.Channel, in.Phone, in.Username)
	if err != nil {
		return nil, err
	}
	if err := verifyMemberPasswordResetCaptcha(ctx, in.CaptchaID, in.CaptchaAnswer); err != nil {
		return nil, err
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmMember, "send", memberPasswordResetSendIPLimit, memberPasswordResetIPWindow); err != nil {
		return nil, memberPasswordResetError(err)
	}
	subject := target.subject()
	if err := passwordreset.Reserve(ctx, subject); err != nil {
		return nil, memberPasswordResetError(err)
	}
	result := &model.PasswordResetSendOutput{Message: passwordreset.SentMessage(ctx), RetryAfterSeconds: int(passwordreset.ResendInterval / time.Second)}
	account, err := findMemberPasswordResetAccount(ctx, target)
	if err != nil {
		return nil, err
	}
	receiver := target.receiver(account)
	if !account.eligible() || receiver == "" {
		return result, nil
	}
	code, err := passwordreset.Issue(ctx, subject, account.Id)
	if err != nil {
		return nil, memberPasswordResetError(err)
	}
	memberPasswordResetDeliver(ctx, passwordreset.Delivery{Realm: passwordreset.RealmMember, TenantID: tenant, Channel: target.channel, Receiver: receiver, Code: code})
	return result, nil
}

// ResetPasswordByCode 是会员找回密码第二步：核对验证码后设置新密码，并让该会员已有的全部会话失效。
func (s *MemberService) ResetPasswordByCode(ctx context.Context, in model.MemberPasswordResetInput) error {
	tenant, err := memberPasswordResetSite(ctx, in.TenantID, in.Host)
	if err != nil {
		return err
	}
	target, err := newMemberPasswordResetTarget(tenant, in.Channel, in.Phone, in.Username)
	if err != nil {
		return err
	}
	if !memberPasswordResetCodePattern.MatchString(in.Code) {
		return memberAuthError("member_auth.password_reset_code_invalid")
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmMember, "reset", memberPasswordResetResetIPLimit, memberPasswordResetIPWindow); err != nil {
		return memberPasswordResetError(err)
	}
	// 按会员所属租户的密码规则校验；规则不满足时不核对验证码，也不计输错次数。
	tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant})
	if err := systemcredential.ValidatePassword(tenantCtx, in.NewPassword); err != nil {
		return err
	}
	subject := target.subject()
	account, err := findMemberPasswordResetAccount(ctx, target)
	if err != nil {
		return err
	}
	// 会员不存在时没有签发过验证码，Verify 一定失败，返回与验证码错误相同的提示。
	if in.Invitation {
		subject = passwordreset.Invitation(tenant, account.Id, account.Email, true)
	}
	if err := passwordreset.Verify(ctx, subject, account.Id, in.Code); err != nil {
		return memberPasswordResetError(err)
	}
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	hash, err := systemcredential.HashPassword(in.NewPassword)
	if err != nil {
		return err
	}
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return applyMemberPasswordResetTx(ctx, tx, target, subject, in, hash)
	})
	if err != nil {
		return memberPasswordResetError(err)
	}
	membersessions.Cleanup(ctx, tenant, account.Id)
	return nil
}

// applyMemberPasswordResetTx 锁住会员行后复核账号、写入新密码并消费验证码；并发提交同一验证码只有一个能成功。
func applyMemberPasswordResetTx(ctx context.Context, tx gdb.TX, target memberPasswordResetTarget, subject passwordreset.Subject, in model.MemberPasswordResetInput, hash string) error {
	account, err := findMemberPasswordResetAccountTx(ctx, tx, target, true)
	if err != nil {
		return err
	}
	// 签发后邮箱被后台改掉（验证状态清除）时，这次找回不再有效。
	if !account.eligible() || (!in.Invitation && target.receiver(account) == "") || (in.Invitation && target.channel != passwordreset.ChannelEmail) {
		return passwordreset.ErrInvalidCode
	}
	var verified *gtime.Time
	if in.Invitation {
		if account.LastLoginAt != nil || account.Password == "" || account.Email == "" || subject.Target != account.Email || account.LockedUntil != nil && account.LockedUntil.After(gtime.Now()) {
			return passwordreset.ErrInvalidCode
		}
		verified = gtime.Now()
	}
	if passwordcheck.Matches(account.Password, in.NewPassword) {
		return inputerror.Invalid("auth.new_password_same")
	}
	if err := setMemberPasswordTx(ctx, tx, target.tenant, do.TenantMember{TenantId: target.tenant, Id: account.Id}, in.NewPassword, hash, true,
		do.TenantMember{EmailVerifiedAt: verified, LoginFailureResetAt: gtime.Now()}); err != nil {
		return err
	}
	// 新密码通过历史密码检查、写入之后才消费验证码（理由见后台的 applyAdminPasswordResetTx）。
	if err := passwordreset.Consume(ctx, subject, account.Id, in.Code); err != nil {
		return err
	}
	if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, target.tenant, account.Id); err != nil {
		return err
	}
	return memberAuthAuditTx(ctx, tx, target.tenant, account.Id, account.IdentityId, target.channel, "password_reset", "success")
}

var tenantRuntimeSvc = tenantruntime.New()
