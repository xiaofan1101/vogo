package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/passwordcheck"
	"vogo/utility/snowflake"
)

type Service struct {
	configSvc   *systemconfig.Service
	loginLogSvc *systemauditlog.LoginLogService
}

func New() *Service {
	return &Service{
		configSvc:   systemconfig.New(),
		loginLogSvc: systemauditlog.NewLoginLogService(),
	}
}

func accountLoginUnavailableError(status string) error {
	code := consts.CodeNoPermission
	if status == systemaccess.AccountEffectiveStatusDisabled {
		code = consts.CodeUserNotFound
	}
	return inputerror.New(code, systemaccess.AccountEffectiveStatusKey(status))
}

// adminLoginAccount 是登录时读取并加锁的后台账号；登录日志归属到查到的账号，用户名不存在时 Id 保持 0（UnresolvedLoginUserId）。
type adminLoginAccount struct {
	Id                      int64       `json:"id"`
	Username                string      `json:"username"`
	Password                string      `json:"password"`
	RealName                string      `json:"real_name"`
	Status                  int         `json:"status"`
	TenantId                string      `json:"tenant_id"`
	PasswordChangeRequestID int64       `json:"password_change_request_id"`
	MustChangePassword      bool        `json:"must_change_password"`
	LocalLoginEnabled       bool        `json:"local_login_enabled"`
	IdentitySourceId        int64       `json:"identity_source_id"`
	ValidFrom               *gtime.Time `json:"valid_from"`
	ValidUntil              *gtime.Time `json:"valid_until"`
	LockedUntil             *gtime.Time `json:"locked_until"`
	FailureResetAt          *gtime.Time `json:"login_failure_reset_at"`
	MfaRequired             bool        `json:"mfa_required"`
	MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"`
	PasswordChangedAt       *gtime.Time `json:"password_changed_at"`
}

// adminLoginAccountFields 是 adminLoginAccount 对应的列。
const adminLoginAccountFields = "id, username, password, real_name, status, tenant_id, local_login_enabled, identity_source_id, must_change_password, password_change_request_id, valid_from, valid_until, locked_until, login_failure_reset_at, mfa_required, mfa_enabled_at, password_changed_at"

// Login 用户登录
func (s *Service) Login(ctx context.Context, in model.LoginInput) (res *model.LoginOutput, err error) {
	tenantId := bizctx.NormalizeTenantID(in.TenantID)
	// 限流在查库和写登录日志之前：被拒绝的尝试不再消耗数据库和 bcrypt。
	if in.ExternalIdentityID == 0 {
		if err := systemcredential.LocalLoginRate(ctx, tenantId, strings.ToLower(strings.TrimSpace(in.Username))); err != nil {
			g.Log().Warningf(ctx, "后台本地登录被限流 tenant=%s ip=%s", tenantId, bizctx.ClientIP(ctx))
			return nil, err
		}
		// 密码校验在持有账号行锁的事务里执行，开事务之前领取校验名额，限制同时占用的数据库连接和 CPU。
		release, slotErr := systemcredential.LoginPasswordSlots.Acquire(ctx)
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
		msg := "auth.login_succeeded"
		if !success {
			msg = adminLoginAuditKey(err)
		} else if res != nil && res.MfaRequired {
			msg = systemauditlog.LoginMfaPendingKey
		}
		if res != nil && res.TenantID != "" {
			tenantId = res.TenantID
		}
		if logErr := s.loginLogSvc.Record(ctx, tenantId, user.Id, in.Username, success, msg); logErr != nil {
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
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		// 不存在的账号同样检查，失败过多的提示不能用来判断账号是否存在。
		failureLocked, err := systemauditlog.LoginFailureLockedTx(ctx, tx, tenantId, in.Username, bizctx.ClientIP(ctx), user.FailureResetAt)
		if err != nil {
			return err
		}
		if failureLocked {
			return inputerror.New(consts.CodeNoPermission, "auth.too_many_failures")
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
			return inputerror.New(consts.CodePasswordWrong, systemauditlog.LoginCredentialFailureKey)
		}
		// 本地登录先核对密码：停用、锁定、只能企业登录等状态只在密码正确后提示，不能用来判断账号是否存在。
		if in.ExternalIdentityID == 0 && !passwordcheck.Matches(user.Password, in.Password) {
			passwordFailed = true
			return inputerror.New(consts.CodePasswordWrong, systemauditlog.LoginCredentialFailureKey)
		}
		if err := checkAdminLoginAccountTx(ctx, tx, tenantId, user, in.ExternalIdentityID); err != nil {
			return err
		}
		// 本地密码和企业身份源都须完成账号的二次验证，第一步只发票据。
		if user.MfaEnabledAt != nil {
			mfaPending = true
			return nil
		}
		res, err = s.issueAdminLoginTx(ctx, tx, user)
		return err
	})
	if passwordFailed {
		// 失败记录是登录失败锁定的计数依据，写入失败时不能当作普通的密码错误返回。
		if recordErr := s.loginLogSvc.Record(ctx, tenantId, user.Id, in.Username, false, systemauditlog.LoginCredentialFailureKey); recordErr != nil {
			return nil, gerror.Wrap(recordErr, "记录登录失败失败")
		}
		loginAuditRecorded = true
	}
	if err != nil {
		return nil, err
	}
	if mfaPending {
		return startLoginMfa(ctx, user, in.ExternalIdentityID)
	}
	if res == nil {
		return nil, inputerror.New(consts.CodePasswordWrong, "auth.credentials_invalid")
	}
	if err = saveAdminLoginSession(ctx, res); err != nil {
		return nil, err
	}
	return res, nil
}

// checkAdminLoginAccountTx 在凭据通过后检查账号能否登录：有效期和状态、管理员锁定、登录方式与身份源状态。
func checkAdminLoginAccountTx(ctx context.Context, tx gdb.TX, tenantId string, user adminLoginAccount, externalIdentityID int64) error {
	accountStatus := systemaccess.AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
	if accountStatus != systemaccess.AccountEffectiveStatusActive {
		return accountLoginUnavailableError(accountStatus)
	}
	if systemauditlog.AdminUserLockedAt(time.Now(), user.LockedUntil) {
		return inputerror.New(consts.CodeNoPermission, "auth.account_locked")
	}
	if externalIdentityID > 0 {
		count, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenantId, Id: externalIdentityID, UserId: user.Id, SourceId: user.IdentitySourceId, Status: "active"}).Count()
		if err != nil {
			return err
		}
		if count != 1 || user.IdentitySourceId == 0 {
			return systemaccess.AuthSessionExpiredError()
		}
	} else if !user.LocalLoginEnabled || user.IdentitySourceId != 0 {
		return inputerror.New(consts.CodePasswordWrong, "auth.use_identity_source")
	}
	return systemsession.ValidateAdminIdentityTx(ctx, tx, tenantId, user.Id, user.IdentitySourceId)
}

// issueAdminLoginTx 为已通过全部认证的账号签发访问令牌，并记录最近登录时间。
func (s *Service) issueAdminLoginTx(ctx context.Context, tx gdb.TX, user adminLoginAccount) (*model.LoginOutput, error) {
	// 所有登录方式（本地密码、二次验证第二步、企业身份源）签发令牌前都再检查一次后台登录 IP 白名单。
	if !AdminIPAllowedTx(ctx, tx, user.TenantId, bizctx.ClientIP(ctx)) {
		return nil, adminIPNotAllowedLoginError()
	}
	sessionVersion, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, user.TenantId, user.Id)
	if err != nil {
		return nil, gerror.Wrap(err, "读取账号会话版本失败")
	}
	roleIds, err := systemaccess.RoleIdsForUserTx(ctx, tx, user.TenantId, user.Id)
	if err != nil {
		return nil, err
	}
	sessionId := fmt.Sprintf("%d", snowflake.GenID())
	// 服务端在线会话与访问令牌同时到期：没有刷新令牌，令牌过期后重新登录。
	accessToken, sessionMaxAge, err := s.generateAccessToken(ctx, tx, user.Id, user.TenantId, user.Username, roleIds, sessionId, sessionVersion, user.PasswordChangeRequestID, user.ValidUntil)
	if err != nil {
		return nil, gerror.Wrap(err, "生成 AccessToken 失败")
	}
	singleSessionOnly := s.configSvc.RuntimeBoolForTenantTx(ctx, tx, user.TenantId, "auth.singleSessionOnly", false)
	passwordExpired := systemcredential.AdminPasswordExpiredTx(ctx, tx, user.TenantId, user.PasswordChangedAt, user.LocalLoginEnabled, user.IdentitySourceId)
	roleCodes, err := systemaccess.RoleCodesForIdsTx(ctx, tx, user.TenantId, roleIds)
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
		Roles:              roleCodes,
		AccessToken:        accessToken,
		SessionMaxAge:      sessionMaxAge,
		SingleSessionOnly:  singleSessionOnly,
		MustChangePassword: user.MustChangePassword || user.PasswordChangeRequestID != 0 || passwordExpired,
		PasswordExpired:    passwordExpired,
		MfaSetupRequired:   systemcredential.AccountMfaSetupRequiredTx(ctx, tx, user.TenantId, user.MfaEnabledAt, user.MfaRequired),
		SessionID:          sessionId,
		SessionVersion:     sessionVersion,
	}, nil
}

// saveAdminLoginSession 保存服务端在线会话，与访问令牌同时到期。
func saveAdminLoginSession(ctx context.Context, res *model.LoginOutput) error {
	requestContext := bizctx.Current(ctx)
	if saveErr := onlineSvc.SaveSession(
		ctx, res.TenantID, res.UserID, res.SessionID, res.Username, res.RealName,
		requestContext.ClientIP, requestContext.UserAgent, res.SessionMaxAge, res.SingleSessionOnly,
	); saveErr != nil {
		return gerror.Wrap(saveErr, "保存在线会话失败")
	}
	return nil
}

// adminLoginAuditKey 返回登录日志里的说明编码：成功为登录成功；凭据、权限、验证码、二次验证类的失败记具体原因，其余记登录失败。
func adminLoginAuditKey(err error) string {
	if err == nil {
		return "auth.login_succeeded"
	}
	switch gerror.Code(err).Code() {
	case consts.CodePasswordWrong, consts.CodeNoPermission, consts.CodeUserNotFound, consts.CodeCaptchaRequired, consts.CodeCaptchaInvalid, consts.CodeMfaTicketInvalid:
		if message, ok := inputerror.Message(err); ok && len(message.Params) == 0 {
			return message.Key
		}
	}
	return "auth.login_failed"
}

// generateAccessToken 生成访问令牌并返回它的有效秒数（不超过账号有效期），在线会话按同一时长保存。
func (s *Service) generateAccessToken(ctx context.Context, tx gdb.TX, userId int64, tenantId, username string, roleIds []int64, sessionId string, sessionVersion, passwordChangeRequestID int64, validUntil *gtime.Time) (string, int, error) {
	minutes := s.configSvc.RuntimeIntForTenantTx(ctx, tx, tenantId, "auth.accessTokenExpireMinutes", 120)
	if minutes <= 0 {
		minutes = 120
	}
	expireSeconds := capAccountLifetimeSeconds(minutes*60, validUntil)
	if expireSeconds <= 0 {
		return "", 0, systemaccess.AccountSessionUnavailableError(systemaccess.AccountEffectiveStatusExpired)
	}
	accessToken, err := token.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, sessionVersion, passwordChangeRequestID, expireSeconds)
	return accessToken, expireSeconds, err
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
func (s *Service) GetAccessCodes(ctx context.Context) ([]string, error) {
	return systemaccess.GetAccessCodes(ctx, bizctx.UserID(ctx))
}

var onlineSvc = systemsession.New()
