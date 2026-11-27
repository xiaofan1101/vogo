package system

import (
	"context"
	"fmt"
	"strconv"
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
	// 登录日志归属到查到的本地账号；用户名不存在时 user.Id 保持 0（UnresolvedLoginUserId）。
	var user struct {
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
	}
	loginAuditRecorded := false
	defer func() {
		if loginAuditRecorded {
			return
		}
		success := err == nil
		msg := "登录成功"
		if !success {
			msg = adminLoginAuditMessage(err)
		}
		if res != nil && res.TenantID != "" {
			tenantId = res.TenantID
		}
		if logErr := LoginLog().Record(ctx, tenantId, user.Id, in.Username, success, msg); logErr != nil {
			g.Log().Warningf(ctx, "写入登录日志失败 error=%s", safelog.DiagnosticError(logErr))
		}
	}()

	passwordFailed := false

	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		err = dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, username, password, real_name, avatar, status, tenant_id, local_login_enabled, identity_source_id, must_change_password, valid_from, valid_until, locked_until, login_failure_reset_at").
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

		accountStatus := AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
		if accountStatus != AccountEffectiveStatusActive {
			return accountLoginUnavailableError(accountStatus)
		}
		if adminUserLockedAt(time.Now(), user.LockedUntil) {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "账号已被锁定，请联系管理员")
		}

		if in.ExternalIdentityID > 0 {
			count, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenantId, Id: in.ExternalIdentityID, UserId: user.Id, SourceId: user.IdentitySourceId, Status: "active"}).Count()
			if err != nil {
				return err
			}
			if count != 1 || user.IdentitySourceId == 0 {
				return AuthSessionExpiredError()
			}
		} else if !user.LocalLoginEnabled || user.IdentitySourceId != 0 {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "请使用账号所属的企业身份源登录")
		}
		if err := ValidateAdminIdentityTx(ctx, tx, tenantId, user.Id, user.IdentitySourceId); err != nil {
			return err
		}

		sessionVersion, err := ensureAdminSessionVersionTx(ctx, tx, user.TenantId, user.Id)
		if err != nil {
			return gerror.Wrap(err, "读取账号会话版本失败")
		}

		roleIds, err := RoleIdsForUserTx(ctx, tx, user.TenantId, user.Id)
		if err != nil {
			return err
		}

		sessionId := fmt.Sprintf("%d", utility.GenID())
		accessToken, err := s.generateAccessToken(ctx, tx, user.Id, user.TenantId, user.Username, roleIds, sessionId, sessionVersion, user.ValidUntil)
		if err != nil {
			return gerror.Wrap(err, "生成 AccessToken 失败")
		}
		refreshToken, refreshMaxAge, err := s.generateRefreshToken(ctx, tx, user.Id, user.TenantId, sessionId, sessionVersion, user.ValidUntil)
		if err != nil {
			return gerror.Wrap(err, "生成 RefreshToken 失败")
		}
		singleSessionOnly := systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, user.TenantId, "auth.singleSessionOnly", false)

		roleCodes, err := roleCodesForIdsTx(ctx, tx, user.TenantId, roleIds)
		if err != nil {
			return err
		}
		// 记录最近登录时间；Unscoped 避免自动刷新修改时间，登录不算修改账号。
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: user.TenantId, Id: user.Id}).
			Data(do.AdminUser{LastLoginAt: gtime.Now()}).Update(); err != nil {
			return err
		}

		res = &model.LoginOutput{
			UserID:             user.Id,
			TenantID:           user.TenantId,
			Username:           user.Username,
			RealName:           user.RealName,
			Avatar:             user.Avatar,
			Roles:              roleCodes,
			AccessToken:        accessToken,
			RefreshToken:       refreshToken,
			RefreshMaxAge:      refreshMaxAge,
			SingleSessionOnly:  singleSessionOnly,
			MustChangePassword: user.MustChangePassword,
			SessionID:          sessionId,
			SessionVersion:     sessionVersion,
		}
		return nil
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
	if res == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}
	requestContext := bizctx.Current(ctx)
	if saveErr := Online().SaveSession(
		ctx, res.TenantID, res.UserID, res.SessionID, res.Username, res.RealName,
		requestContext.ClientIP, requestContext.UserAgent, res.RefreshMaxAge, res.SingleSessionOnly,
	); saveErr != nil {
		return nil, gerror.Wrap(saveErr, "保存在线会话失败")
	}
	return
}

func adminLoginAuditMessage(err error) string {
	if err == nil {
		return "登录成功"
	}
	switch gerror.Code(err).Code() {
	case consts.CodePasswordWrong, consts.CodeNoPermission, consts.CodeUserNotFound:
		if current := gerror.Current(err); current != nil {
			return current.Error()
		}
	}
	return "登录失败"
}

// RefreshToken 刷新 Token
func (s *sAuth) RefreshToken(ctx context.Context, refreshTokenStr string) (string, error) {
	if refreshTokenStr == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}

	claims, err := utility.ParseRefreshToken(ctx, refreshTokenStr)
	if err != nil {
		return "", gerror.NewCode(gcode.New(consts.CodeTokenExpired, "", nil), "RefreshToken 已过期")
	}

	userId, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userId <= 0 {
		return "", AuthSessionExpiredError()
	}
	tenantId := ""
	if len(claims.Audience) > 0 {
		tenantId = claims.Audience[0]
	}
	tenantId = bizctx.NormalizeTenantID(tenantId)
	sessionId := claims.ID
	if sessionId == "" {
		return "", AuthSessionExpiredError()
	}
	if !Online().MatchSession(ctx, tenantId, userId, sessionId) {
		return "", AuthSessionExpiredError()
	}

	var user struct {
		Id               int64       `json:"id"`
		Username         string      `json:"username"`
		Status           int         `json:"status"`
		ValidFrom        *gtime.Time `json:"valid_from"`
		ValidUntil       *gtime.Time `json:"valid_until"`
		SessionVersion   int64       `json:"session_version"`
		IdentitySourceId int64       `json:"identity_source_id"`
	}

	var (
		token         string
		accountStatus string
	)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		err = dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, username, status, identity_source_id, valid_from, valid_until, COALESCE((SELECT version FROM auth_session_version WHERE tenant_id = admin_user.tenant_id AND principal_type = 'admin' AND principal_id = admin_user.id), 0) AS session_version").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&user)
		if err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if user.Id == 0 {
			return AuthSessionExpiredError()
		}

		accountStatus = AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
		if accountStatus != AccountEffectiveStatusActive {
			return nil
		}
		if !SessionVersionsMatch(user.SessionVersion, claims.SessionVersion) {
			return AuthSessionExpiredError()
		}

		if err := ValidateAdminIdentityTx(ctx, tx, tenantId, user.Id, user.IdentitySourceId); err != nil {
			return err
		}
		refreshRoleIds, roleErr := RoleIdsForUserTx(ctx, tx, tenantId, user.Id)
		if roleErr != nil {
			return roleErr
		}

		token, err = s.generateAccessToken(ctx, tx, user.Id, tenantId, user.Username, refreshRoleIds, sessionId, claims.SessionVersion, user.ValidUntil)
		return err
	})
	if err != nil {
		return "", err
	}
	if accountStatus != AccountEffectiveStatusActive {
		CleanupAdminSessionCache(ctx, tenantId, user.Id)
		return "", accountSessionUnavailableError(accountStatus)
	}
	return token, nil
}

func (s *sAuth) generateAccessToken(ctx context.Context, tx gdb.TX, userId int64, tenantId, username string, roleIds []int64, sessionId string, sessionVersion int64, validUntil *gtime.Time) (string, error) {
	minutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "auth.accessTokenExpireMinutes", 120)
	if minutes <= 0 {
		minutes = 120
	}
	expireSeconds := capAccountLifetimeSeconds(minutes*60, validUntil)
	if expireSeconds <= 0 {
		return "", accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}
	return utility.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, sessionVersion, expireSeconds)
}

func (s *sAuth) generateRefreshToken(ctx context.Context, tx gdb.TX, userId int64, tenantId, sessionId string, sessionVersion int64, validUntil *gtime.Time) (string, int, error) {
	days := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "auth.refreshTokenExpireDays", 7)
	if days <= 0 {
		days = 7
	}
	maxAge := capAccountLifetimeSeconds(days*24*60*60, validUntil)
	if maxAge <= 0 {
		return "", 0, accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}
	token, err := utility.GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx, userId, tenantId, sessionId, sessionVersion, maxAge)
	return token, maxAge, err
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
