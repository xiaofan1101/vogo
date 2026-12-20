package member

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/passwordcheck"
	"vogo/utility/snowflake"
)

const portalMemberInsertSQL = `
	INSERT INTO tenant_member
		(id,tenant_id,user_id,username,phone,password,nickname,real_name,birthday,status,register_at,register_ip,
		 terms_version,privacy_version,legal_accepted_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	ON CONFLICT (tenant_id,user_id) DO NOTHING`

func insertPortalMemberTx(ctx context.Context, tx gdb.TX, data do.TenantMember) error {
	result, err := tx.ExecContext(ctx, portalMemberInsertSQL,
		data.Id, data.TenantId, data.UserId, data.Username, data.Phone, data.Password,
		data.Nickname, data.RealName, data.Birthday, data.Status, data.RegisterAt, data.RegisterIp,
		data.TermsVersion, data.PrivacyVersion, data.LegalAcceptedAt,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errGeneratedMemberUserIDConflict
	}
	return nil
}

// portalRegisterIPLimit 会员门户注册按 IP 限流：同一 IP 每分钟允许的注册请求次数。注册不需要登录，每次都要做 bcrypt。
const portalRegisterIPLimit = 20

// PortalRegister 会员门户注册：限流、各项输入检查和协议同意检查在 bcrypt 之前；哈希前领取会员门户的密码名额，不占后台登录的名额。
func (s *sMember) PortalRegister(ctx context.Context, input *model.MemberPortalRegisterInput) error {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return err
	}
	if err = memberAuthIPRate(ctx, site.TenantId, "register-ip", portalRegisterIPLimit, 60); err != nil {
		return err
	}
	if err = ensureMemberTenantUsable(ctx, site.TenantId); err != nil {
		return err
	}
	username := normalizeMemberIdentity(input.Username)
	if !isValidMemberIdentity(username) {
		return inputerror.New(consts.CodeParamInvalid, "member.account_required")
	}
	if err := systemcredential.ValidatePassword(ctx, input.Password); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(input.Birthday)
	if err != nil {
		return err
	}
	legal, err := memberLegalAcceptanceFor(ctx, site.TenantId, memberLegalConsent{Agreed: input.Agreed, TermsVersion: input.TermsVersion, PrivacyVersion: input.PrivacyVersion})
	if err != nil {
		return err
	}
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	hash, err := systemcredential.HashPassword(input.Password)
	if err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		memberId := snowflake.GenID()
		_, err := insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
			return insertPortalMemberTx(ctx, tx, do.TenantMember{
				Id:         memberId,
				TenantId:   site.TenantId,
				UserId:     memberUserID,
				Username:   username,
				Phone:      "", // 联系手机号由后台录入；登录手机号经短信验证后单独绑定。邮箱注册后在会员中心验证绑定。
				Password:   hash,
				Nickname:   input.Nickname,
				RealName:   strings.TrimSpace(input.RealName),
				Birthday:   birthday,
				Status:     consts.StatusEnabled,
				RegisterAt: gtime.Now(),
				RegisterIp: registerClientIpFromContext(ctx),
				// 会员同意的协议版本和同意时间，与会员记录一起写入。
				TermsVersion:    legal.TermsVersion,
				PrivacyVersion:  legal.PrivacyVersion,
				LegalAcceptedAt: legal.AcceptedAt,
			})
		})
		return memberUniqueConflictError(err, false)
	})
}

// 会员门户密码登录限流：同一 IP 每分钟、同一账号每 5 分钟允许的尝试次数。
const (
	portalLoginIPLimit      = 60
	portalLoginAccountLimit = 10
)

func (s *sMember) PortalLogin(ctx context.Context, input *model.MemberPortalLoginInput) (res *model.MemberPortalLoginOutput, err error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	username := normalizeMemberIdentity(input.Username)
	// 限流在查库和写登录日志之前：被拒绝的尝试不再消耗数据库和 bcrypt。
	if err = memberAuthIPRate(ctx, site.TenantId, "password-ip", portalLoginIPLimit, 60); err != nil {
		return nil, err
	}
	if err = memberAuthRate(ctx, site.TenantId, "password-account", username, portalLoginAccountLimit, 300); err != nil {
		return nil, err
	}
	if err = ensureMemberTenantUsable(ctx, site.TenantId); err != nil {
		return nil, err
	}
	// bcrypt 在下面的事务里执行：先领会员门户的密码名额再开事务，并发再多也只占有限的 CPU 和数据库连接。
	// 名额占满被拒绝的请求和限流一样不算一次登录尝试，不写登录日志。
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var member entity.TenantMember
	var restored bool
	// 失败在这里记登录日志；成功（含待二次验证）由 beginMemberLogin 记录。
	defer func() {
		if err == nil {
			return
		}
		if logErr := recordMemberLogin(ctx, site.TenantId, member.Id, username, false, false, portalLoginAuditKey(err)); logErr != nil {
			g.Log().Warningf(ctx, "写入会员登录日志失败: %s", safelog.DiagnosticError(logErr))
		}
	}()
	var sessionVersion int64
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		// 账号名唯一索引包含已删除的会员，按账号名最多查到一个；已删除的也要查到，本人注销的会员登录即恢复。
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
			Fields("id, user_id, username, password, nickname, status, local_login_enabled, deleted_at, deleted_by, anonymized_at, login_failure_reset_at, valid_from, valid_until, locked_until").
			Where(do.TenantMember{TenantId: site.TenantId, Username: username}).
			LockUpdate().
			Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		// 同一 IP 对这个账号失败过多时暂停登录，在验证码和密码之前判断；不存在的账号同样检查。
		failureLocked, lockErr := portalLoginFailureLockedTx(ctx, tx, site.TenantId, username, bizctx.ClientIP(ctx), member.LoginFailureResetAt)
		if lockErr != nil {
			return lockErr
		}
		if failureLocked {
			return inputerror.New(consts.CodeNoPermission, portalLoginLockedKey)
		}
		// 失败较多时先校验图形验证码再核对密码；不存在的账号同样要求，提示不能用来判断账号是否存在。
		if err := checkPortalLoginCaptchaTx(ctx, tx, site.TenantId, username, bizctx.ClientIP(ctx), input.CaptchaId, input.CaptchaAnswer); err != nil {
			return err
		}
		// 账号不存在时 Password 为空，Matches 仍执行一次 bcrypt，避免响应时间暴露账号是否存在。
		matched := passwordcheck.Matches(member.Password, input.Password)
		if member.Id == 0 || !member.LocalLoginEnabled || !matched {
			return inputerror.New(consts.CodePasswordWrong, portalLoginFailureKey)
		}
		// 密码核对通过后才区分删除状态，不能用来判断账号是否存在。
		if member.DeletedAt != nil && !memberSelfDeletedRestorable(member) {
			return inputerror.New(consts.CodeUserNotFound, "member.account_unavailable")
		}
		if member.Status != consts.StatusEnabled {
			return inputerror.New(consts.CodeUserNotFound, "member.disabled")
		}
		if !memberAvailable(member, time.Now()) {
			return inputerror.Invalid("member.account_unavailable")
		}
		if member.DeletedAt != nil {
			if err := restoreSelfDeletedMemberTx(ctx, tx, site.TenantId, member.Id); err != nil {
				return err
			}
			restored = true
		}
		sessionVersion, err = systemsession.EnsureMemberSessionVersionTx(ctx, tx, site.TenantId, member.Id)
		if err != nil {
			return err
		}
		_, err := dao.TenantMember.Ctx(ctx).TX(tx).
			Where(do.TenantMember{Id: member.Id, TenantId: site.TenantId}).
			Data(do.TenantMember{LastLoginAt: gtime.Now()}).
			Update()
		return err
	})
	if err != nil {
		return nil, err
	}
	// 开启了二次验证的会员先不签发令牌，返回第二步票据。
	result, err := beginMemberLogin(ctx, site.TenantId, member, sessionVersion, memberSessionSource{Method: "password"}, restored)
	if err != nil {
		return nil, err
	}
	if result.Status == "mfa_required" {
		return &model.MemberPortalLoginOutput{TenantId: site.TenantId, MfaRequired: true, MfaTicket: result.MfaTicket}, nil
	}
	return &model.MemberPortalLoginOutput{
		AccessToken: result.AccessToken,
		TenantId:    site.TenantId,
		MemberId:    member.Id,
		UserId:      member.UserId,
		Username:    member.Username,
		Nickname:    member.Nickname,
		Restored:    restored,
	}, nil
}

func (s *sMember) PortalProfile(ctx context.Context, input *model.MemberPortalProfileInput) (*model.MemberPortalProfileOutput, error) {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return nil, inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
	}
	var profile model.MemberPortalProfileOutput
	err := tenancy.Service().WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.TenantMember.Ctx(ctx).TX(tx).
			Fields("id, tenant_id, user_id, username, phone, email, email_verified_at IS NOT NULL AS email_verified, nickname, real_name, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, gender, COALESCE(TO_CHAR(birthday, 'YYYY-MM-DD'), '') AS birthday, COALESCE(level_id, 0) AS level_id, COALESCE(group_id, 0) AS group_id, points, balance, status, register_at, register_ip, COALESCE((SELECT version FROM auth_session_version WHERE tenant_id = tenant_member.tenant_id AND principal_type = 'member' AND principal_id = tenant_member.id), 0) AS session_version").
			Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Scan(&profile); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		// 会员中心打开时读一次维护状态：租户在维护中时页面顶部显示提示条（只能看、不能改）。
		inMaintenance, err := tenancy.InMaintenanceTx(ctx, tx, input.TenantId)
		profile.TenantInMaintenance = inMaintenance
		return err
	})
	if err != nil {
		return nil, err
	}
	if profile.Id == 0 || profile.Status != consts.StatusEnabled || profile.Username != input.Username ||
		!systemsession.SessionVersionsMatch(profile.SessionVersion, input.SessionVersion) {
		return nil, inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
	}
	profile.AvatarUrl = memberAvatarURL(ctx, input.TenantId, profile.AvatarAttachmentId)
	profile.EmailChangeAvailable = memberEmailReady(ctx)
	def, _ := systemconfig.DefinitionFor(systemconfig.MemberDeletedRetentionYearsKey)
	profile.DeletedRetentionYears = systemconfig.Config().RuntimeIntForTenant(ctx, consts.DefaultTenantId, def.Key, gconv.Int(def.Default))
	return &profile, nil
}

// portalLoginAuditKey 返回会员登录日志里的说明编码：成功为登录成功；凭据、验证码类的失败记具体原因，其余记登录失败。
func portalLoginAuditKey(err error) string {
	if err == nil {
		return "member.login_succeeded"
	}
	switch gerror.Code(err).Code() {
	case consts.CodePasswordWrong, consts.CodeUserNotFound, consts.CodeCaptchaRequired, consts.CodeCaptchaInvalid:
		if message, ok := inputerror.Message(err); ok && len(message.Params) == 0 {
			return message.Key
		}
	}
	return "member.login_failed"
}

func nilMemberId(memberId int64) interface{} {
	if memberId <= 0 {
		return gdb.Raw("NULL")
	}
	return memberId
}
