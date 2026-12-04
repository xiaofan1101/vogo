package system

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/passwordcheck"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
	"vogo/utility"
)

type sAuth struct{}

var authService = &sAuth{}

func Auth() *sAuth {
	return authService
}

func AuthSessionExpiredError() error {
	return gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "会话已过期，请重新登录")
}

func accountLoginUnavailableError(status string) error {
	code := consts.CodeNoPermission
	if status == AccountEffectiveStatusDisabled {
		code = consts.CodeUserNotFound
	}
	return gerror.NewCode(gcode.New(code, "", nil), AccountEffectiveStatusMessage(status))
}

func accountSessionUnavailableError(status string) error {
	return gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), AccountEffectiveStatusMessage(status))
}

// adminLoginAccount 是登录时读取并加锁的后台账号；登录日志归属到查到的账号，用户名不存在时 Id 保持 0（UnresolvedLoginUserId）。
type adminLoginAccount struct {
	Id                 int64       `json:"id"`
	Username           string      `json:"username"`
	Password           string      `json:"password"`
	RealName           string      `json:"real_name"`
	Avatar             string      `json:"avatar"`
	Status             int         `json:"status"`
	TenantId           string      `json:"tenant_id"`
	MustChangePassword bool        `json:"must_change_password"`
	LocalLoginEnabled  bool        `json:"local_login_enabled"`
	IdentitySourceId   int64       `json:"identity_source_id"`
	ValidFrom          *gtime.Time `json:"valid_from"`
	ValidUntil         *gtime.Time `json:"valid_until"`
	LockedUntil        *gtime.Time `json:"locked_until"`
	FailureResetAt     *gtime.Time `json:"login_failure_reset_at"`
	MfaEnabledAt       *gtime.Time `json:"mfa_enabled_at"`
	PasswordChangedAt  *gtime.Time `json:"password_changed_at"`
}

// adminLoginAccountFields 是 adminLoginAccount 对应的列。
const adminLoginAccountFields = "id, username, password, real_name, avatar, status, tenant_id, local_login_enabled, identity_source_id, must_change_password, valid_from, valid_until, locked_until, login_failure_reset_at, mfa_enabled_at, password_changed_at"

// Login 用户登录
func (s *sAuth) Login(ctx context.Context, in model.LoginInput) (res *model.LoginOutput, err error) {
	tenantId := bizctx.NormalizeTenantID(in.TenantID)
	// 限流在查库和写登录日志之前：被拒绝的尝试不再消耗数据库和 bcrypt。
	if in.ExternalIdentityID == 0 {
		if err := localLoginRate(ctx, tenantId, strings.ToLower(strings.TrimSpace(in.Username))); err != nil {
			g.Log().Warningf(ctx, "后台本地登录被限流 tenant=%s ip=%s", tenantId, bizctx.ClientIP(ctx))
			return nil, err
		}
		// 密码校验在持有账号行锁的事务里执行，开事务之前领取校验名额，限制同时占用的数据库连接和 CPU。
		release, slotErr := loginPasswordSlots.acquire(ctx)
		if slotErr != nil {
			g.Log().Warningf(ctx, "后台本地登录等待密码校验名额超时 tenant=%s ip=%s", tenantId, bizctx.ClientIP(ctx))
			return nil, slotErr
		}
		defer release()
	}
	var user adminLoginAccount
	loginAuditRecorded := false
	defer func() {
		if loginAuditRecorded {
			return
		}
		success := err == nil
		msg := "登录成功"
		if !success {
			msg = adminLoginAuditMessage(err)
		} else if res != nil && res.MfaRequired {
			msg = loginMfaPendingMessage
		}
		if res != nil && res.TenantID != "" {
			tenantId = res.TenantID
		}
		if logErr := LoginLog().Record(ctx, tenantId, user.Id, in.Username, success, msg); logErr != nil {
			g.Log().Warningf(ctx, "写入登录日志失败 error=%s", safelog.DiagnosticError(logErr))
		}
	}()

	passwordFailed := false
	mfaPending := false

	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 名单外的 IP 在查账号和核对密码之前拒绝，不能用来试密码。
		if !AdminIPAllowedTx(ctx, tx, tenantId, bizctx.ClientIP(ctx)) {
			return adminIPNotAllowedLoginError()
		}
		err = dao.AdminUser.Ctx(ctx).TX(tx).
			Fields(adminLoginAccountFields).
			Where(do.AdminUser{Username: in.Username, TenantId: tenantId}).
			LockUpdate().
			Scan(&user)
		if err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		// 不存在的账号同样检查，失败过多的提示不能用来判断账号是否存在。
		failureLocked, err := loginFailureLockedTx(ctx, tx, tenantId, in.Username, bizctx.ClientIP(ctx), user.FailureResetAt)
		if err != nil {
			return err
		}
		if failureLocked {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "登录失败次数过多，请稍后再试")
		}
		if in.ExternalIdentityID == 0 {
			// 失败较多时先校验图形验证码再核对密码，不存在的账号同样要求，提示不能用来判断账号是否存在。
			if err := checkLoginCaptchaTx(ctx, tx, tenantId, in.Username, bizctx.ClientIP(ctx), user.FailureResetAt, in.CaptchaID, in.CaptchaAnswer); err != nil {
				return err
			}
		}
		if user.Id == 0 {
			if in.ExternalIdentityID == 0 {
				passwordcheck.Matches("", in.Password)
			}
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), loginCredentialFailureMessage)
		}
		// 本地登录先核对密码：停用、锁定、只能企业登录等状态只在密码正确后提示，不能用来判断账号是否存在。
		if in.ExternalIdentityID == 0 && !passwordcheck.Matches(user.Password, in.Password) {
			passwordFailed = true
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), loginCredentialFailureMessage)
		}
		if err := checkAdminLoginAccountTx(ctx, tx, tenantId, user, in.ExternalIdentityID); err != nil {
			return err
		}
		// 本地密码登录且已开启二次验证：密码和账号状态都已通过，但先不签发令牌，改为返回二次验证票据。
		// 企业身份源（SSO/LDAP）登录由身份源负责认证强度，不要求本系统的二次验证。
		if in.ExternalIdentityID == 0 && user.MfaEnabledAt != nil {
			mfaPending = true
			return nil
		}
		res, err = s.issueAdminLoginTx(ctx, tx, user)
		return err
	})
	if passwordFailed {
		// 失败记录是登录失败锁定的计数依据，写入失败时不能当作普通的密码错误返回。
		if recordErr := LoginLog().Record(ctx, tenantId, user.Id, in.Username, false, loginCredentialFailureMessage); recordErr != nil {
			return nil, gerror.Wrap(recordErr, "记录登录失败失败")
		}
		loginAuditRecorded = true
	}
	if err != nil {
		return nil, err
	}
	if mfaPending {
		return startLoginMfa(ctx, user)
	}
	if res == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}
	if err = saveAdminLoginSession(ctx, res); err != nil {
		return nil, err
	}
	return res, nil
}

// checkAdminLoginAccountTx 在凭据通过后检查账号能否登录：有效期和状态、管理员锁定、登录方式与身份源状态。
func checkAdminLoginAccountTx(ctx context.Context, tx gdb.TX, tenantId string, user adminLoginAccount, externalIdentityID int64) error {
	accountStatus := AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
	if accountStatus != AccountEffectiveStatusActive {
		return accountLoginUnavailableError(accountStatus)
	}
	if adminUserLockedAt(time.Now(), user.LockedUntil) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "账号已被锁定，请联系管理员")
	}
	if externalIdentityID > 0 {
		count, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenantId, Id: externalIdentityID, UserId: user.Id, SourceId: user.IdentitySourceId, Status: "active"}).Count()
		if err != nil {
			return err
		}
		if count != 1 || user.IdentitySourceId == 0 {
			return AuthSessionExpiredError()
		}
	} else if !user.LocalLoginEnabled || user.IdentitySourceId != 0 {
		return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "请使用账号所属的企业身份源登录")
	}
	return ValidateAdminIdentityTx(ctx, tx, tenantId, user.Id, user.IdentitySourceId)
}

// issueAdminLoginTx 为已通过全部认证的账号签发访问令牌，并记录最近登录时间。
func (s *sAuth) issueAdminLoginTx(ctx context.Context, tx gdb.TX, user adminLoginAccount) (*model.LoginOutput, error) {
	// 所有登录方式（本地密码、二次验证第二步、企业身份源）签发令牌前都再检查一次后台登录 IP 白名单。
	if !AdminIPAllowedTx(ctx, tx, user.TenantId, bizctx.ClientIP(ctx)) {
		return nil, adminIPNotAllowedLoginError()
	}
	sessionVersion, err := ensureAdminSessionVersionTx(ctx, tx, user.TenantId, user.Id)
	if err != nil {
		return nil, gerror.Wrap(err, "读取账号会话版本失败")
	}
	roleIds, err := RoleIdsForUserTx(ctx, tx, user.TenantId, user.Id)
	if err != nil {
		return nil, err
	}
	sessionId := fmt.Sprintf("%d", utility.GenID())
	// 服务端在线会话与访问令牌同时到期：没有刷新令牌，令牌过期后重新登录。
	accessToken, sessionMaxAge, err := s.generateAccessToken(ctx, tx, user.Id, user.TenantId, user.Username, roleIds, sessionId, sessionVersion, user.ValidUntil)
	if err != nil {
		return nil, gerror.Wrap(err, "生成 AccessToken 失败")
	}
	singleSessionOnly := systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, user.TenantId, "auth.singleSessionOnly", false)
	passwordExpired := AdminPasswordExpiredTx(ctx, tx, user.TenantId, user.PasswordChangedAt, user.LocalLoginEnabled, user.IdentitySourceId)
	roleCodes, err := roleCodesForIdsTx(ctx, tx, user.TenantId, roleIds)
	if err != nil {
		return nil, err
	}
	// 记录最近登录时间；Unscoped 避免自动刷新修改时间，登录不算修改账号。
	if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: user.TenantId, Id: user.Id}).
		Data(do.AdminUser{LastLoginAt: gtime.Now()}).Update(); err != nil {
		return nil, err
	}
	return &model.LoginOutput{
		UserID:             user.Id,
		TenantID:           user.TenantId,
		Username:           user.Username,
		RealName:           user.RealName,
		Avatar:             user.Avatar,
		Roles:              roleCodes,
		AccessToken:        accessToken,
		SessionMaxAge:      sessionMaxAge,
		SingleSessionOnly:  singleSessionOnly,
		MustChangePassword: user.MustChangePassword || passwordExpired,
		PasswordExpired:    passwordExpired,
		MfaSetupRequired:   AccountMfaSetupRequiredTx(ctx, tx, user.TenantId, user.IdentitySourceId, user.MfaEnabledAt),
		SessionID:          sessionId,
		SessionVersion:     sessionVersion,
	}, nil
}

// saveAdminLoginSession 保存服务端在线会话，与访问令牌同时到期。
func saveAdminLoginSession(ctx context.Context, res *model.LoginOutput) error {
	requestContext := bizctx.Current(ctx)
	if saveErr := Online().SaveSession(
		ctx, res.TenantID, res.UserID, res.SessionID, res.Username, res.RealName,
		requestContext.ClientIP, requestContext.UserAgent, res.SessionMaxAge, res.SingleSessionOnly,
	); saveErr != nil {
		return gerror.Wrap(saveErr, "保存在线会话失败")
	}
	return nil
}

func adminLoginAuditMessage(err error) string {
	if err == nil {
		return "登录成功"
	}
	switch gerror.Code(err).Code() {
	case consts.CodePasswordWrong, consts.CodeNoPermission, consts.CodeUserNotFound, consts.CodeCaptchaRequired, consts.CodeCaptchaInvalid, consts.CodeMfaTicketInvalid:
		if current := gerror.Current(err); current != nil {
			return current.Error()
		}
	}
	return "登录失败"
}

// generateAccessToken 生成访问令牌并返回它的有效秒数（不超过账号有效期），在线会话按同一时长保存。
func (s *sAuth) generateAccessToken(ctx context.Context, tx gdb.TX, userId int64, tenantId, username string, roleIds []int64, sessionId string, sessionVersion int64, validUntil *gtime.Time) (string, int, error) {
	minutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "auth.accessTokenExpireMinutes", 120)
	if minutes <= 0 {
		minutes = 120
	}
	expireSeconds := capAccountLifetimeSeconds(minutes*60, validUntil)
	if expireSeconds <= 0 {
		return "", 0, accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}
	token, err := utility.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, sessionVersion, expireSeconds)
	return token, expireSeconds, err
}

func capAccountLifetimeSeconds(configuredSeconds int, validUntil *gtime.Time) int {
	if validUntil == nil {
		return configuredSeconds
	}
	remainingSeconds := int(time.Until(validUntil.Time).Seconds())
	if remainingSeconds < configuredSeconds {
		return remainingSeconds
	}
	return configuredSeconds
}

// GetAccessCodes 获取权限码（从数据库查询真实权限）
func (s *sAuth) GetAccessCodes(ctx context.Context) ([]string, error) {
	return Menu().GetAccessCodes(ctx, bizctx.UserID(ctx))
}

// HashPassword 对密码进行 bcrypt 哈希
func (s *sAuth) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// VerifyPassword 校验明文密码与 bcrypt 哈希是否匹配。
func (s *sAuth) VerifyPassword(hash, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "旧密码不正确")
	}
	return nil
}
