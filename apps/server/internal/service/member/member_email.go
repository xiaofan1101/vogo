package member

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/passwordreset"
)

// 会员验证邮箱按来源 IP 段的限额，与会员找回密码相同：会员级的 60 秒 / 24 小时限额之外，
// 再挡住同一来源用多个会员批量发信或猜验证码。
const (
	memberEmailSendIPLimit   = 20
	memberEmailVerifyIPLimit = 30
	memberEmailIPWindow      = 10 * time.Minute
	memberEmailMaxLength     = 160
)

// memberEmailCodeDeliver 投递验证邮箱的验证码；测试替换为同步记录，生产在后台发送。
var memberEmailCodeDeliver = passwordreset.Deliver

// memberEmailReady 返回平台邮件服务是否可用；测试替换。
var memberEmailReady = passwordreset.EmailReady

// memberEmailSubject 是验证邮箱的验证码归属：按会员计数和存放（换邮箱重新获取会让之前的验证码作废），
// 验证码同时绑定新邮箱，换了邮箱的验证码不能通过。
func memberEmailSubject(tenant string, memberID int64, email string) passwordreset.Subject {
	return passwordreset.Subject{Realm: passwordreset.RealmMemberEmail, TenantID: tenant, Account: strconv.FormatInt(memberID, 10), Target: email}
}

// normalizeMemberEmail 规范化并校验会员提交的新邮箱。
func normalizeMemberEmail(ctx context.Context, email string) (string, error) {
	normalized := normalizeMemberIdentity(email)
	if normalized == "" {
		return "", inputerror.Invalid("member.email_required")
	}
	if len(normalized) > memberEmailMaxLength {
		return "", inputerror.Invalid("common.email_too_long")
	}
	if err := g.Validator().Data(normalized).Rules("email").Messages("common.email_invalid").Run(ctx); err != nil {
		return "", inputerror.Invalid("common.email_invalid")
	}
	return normalized, nil
}

// memberEmailCodeError 把验证码引擎的错误换成门户使用的错误码。
func memberEmailCodeError(err error) error {
	switch {
	case errors.Is(err, passwordreset.ErrTooFrequent):
		return memberAuthError("member_auth.auth_rate_limited")
	case errors.Is(err, passwordreset.ErrInvalidCode):
		return memberAuthError("member_auth.email_code_invalid")
	case errors.Is(err, passwordreset.ErrUnavailable):
		return memberAuthError("member_auth.member_auth_unavailable")
	}
	return err
}

// rejectCurrentVerifiedEmail 拒绝把邮箱换成当前已验证的同一个地址；未验证的当前邮箱可以重新验证。
func rejectCurrentVerifiedEmail(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, email string) error {
	count, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: auth.TenantId, Id: auth.MemberId, Email: email}).WhereNotNull("email_verified_at").Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("member.email_same_as_current")
	}
	return nil
}

// SendEmailCode 更换邮箱第一步：核对更换邮箱的再验证许可（不消费），向新邮箱发送验证码。
func (s *MemberAuthService) SendEmailCode(ctx context.Context, in model.MemberEmailCodeInput) (*model.MemberEmailCodeOutput, error) {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	if !memberEmailReady(ctx) {
		return nil, inputerror.Invalid("member.email_service_unavailable")
	}
	email, err := normalizeMemberEmail(ctx, in.Email)
	if err != nil {
		return nil, err
	}
	err = withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, a, true); err != nil {
			return err
		}
		if _, err := memberCheckOperationTx(ctx, tx, a, in.Grant, "change_email"); err != nil {
			return err
		}
		return rejectCurrentVerifiedEmail(ctx, tx, a, email)
	})
	if err != nil {
		return nil, err
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmMemberEmail, "send", memberEmailSendIPLimit, memberEmailIPWindow); err != nil {
		return nil, memberEmailCodeError(err)
	}
	subject := memberEmailSubject(a.TenantId, a.MemberId, email)
	if err := passwordreset.Reserve(ctx, subject); err != nil {
		return nil, memberEmailCodeError(err)
	}
	code, err := passwordreset.Issue(ctx, subject, a.MemberId)
	if err != nil {
		return nil, memberEmailCodeError(err)
	}
	memberEmailCodeDeliver(ctx, passwordreset.Delivery{Realm: passwordreset.RealmMemberEmail, TenantID: a.TenantId, Channel: passwordreset.ChannelEmail, Receiver: email, Code: code})
	return &model.MemberEmailCodeOutput{RetryAfter: int(passwordreset.ResendInterval / time.Second), ExpiresIn: int(passwordreset.CodeTTL / time.Second)}, nil
}

// ChangeEmail 更换邮箱第二步：验证码正确时保存新邮箱、记为已验证并消费许可。
func (s *MemberAuthService) ChangeEmail(ctx context.Context, in model.MemberEmailChangeInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	email, err := normalizeMemberEmail(ctx, in.Email)
	if err != nil {
		return err
	}
	if !memberPasswordResetCodePattern.MatchString(in.Code) {
		return memberAuthError("member_auth.email_code_invalid")
	}
	if err := passwordreset.LimitIP(ctx, passwordreset.RealmMemberEmail, "verify", memberEmailVerifyIPLimit, memberEmailIPWindow); err != nil {
		return memberEmailCodeError(err)
	}
	subject := memberEmailSubject(a.TenantId, a.MemberId, email)
	// 先核对（输错计数），事务内再消费，并发提交同一验证码只有一个能成功。
	if err := passwordreset.Verify(ctx, subject, a.MemberId, in.Code); err != nil {
		return memberEmailCodeError(err)
	}
	return withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, a, true); err != nil {
			return err
		}
		if _, err := memberConsumeOperationTx(ctx, tx, a, in.Grant, "change_email"); err != nil {
			return err
		}
		if err := rejectCurrentVerifiedEmail(ctx, tx, a, email); err != nil {
			return err
		}
		if err := passwordreset.Consume(ctx, subject, a.MemberId, in.Code); err != nil {
			return memberEmailCodeError(err)
		}
		if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: a.TenantId, Id: a.MemberId}).
			Data(do.TenantMember{Email: email, EmailVerifiedAt: gtime.Now()}).Update()); err != nil {
			return err
		}
		return memberAuthAuditTx(ctx, tx, a.TenantId, a.MemberId, 0, "email", "change_email", "success")
	})
}

// UnbindEmail 解除邮箱：消费解除邮箱的再验证许可，清空邮箱和验证时间。
func (s *MemberAuthService) UnbindEmail(ctx context.Context, in model.MemberCredentialInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	return withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if _, err := memberConsumeOperationTx(ctx, tx, a, in.Grant, "unbind_email"); err != nil {
			return err
		}
		if member.Email == "" {
			return inputerror.Invalid("member.email_not_bound")
		}
		if err := clearMemberEmailVerificationTx(ctx, tx, a.TenantId, a.MemberId); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: a.TenantId, Id: a.MemberId}).Data(do.TenantMember{Email: ""}).Update()); err != nil {
			return err
		}
		return memberAuthAuditTx(ctx, tx, a.TenantId, a.MemberId, 0, "email", "unbind_email", "success")
	})
}

// clearMemberEmailVerificationTx 清除会员邮箱的验证时间。约束要求已验证的邮箱不能为空，清空或更换邮箱前先调用；
// do 对象的时间字段不能写入 NULL，沿用匿名结构体写法。
func clearMemberEmailVerificationTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	_, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: memberID}).Data(struct {
		EmailVerifiedAt any `orm:"email_verified_at"`
	}{}).Update()
	return err
}
