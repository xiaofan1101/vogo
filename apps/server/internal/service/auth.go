package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	v1 "vogo/api/admin/common"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sAuth struct{}

var authService = &sAuth{}

func Auth() *sAuth {
	return authService
}

func normalizeTenantId(tenantId string) string {
	tenantId = strings.TrimSpace(tenantId)
	if tenantId == "" {
		return "default"
	}
	return tenantId
}

func authSessionExpiredError() error {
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
func (s *sAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	tenantId := normalizeTenantId(req.TenantId)
	defer func() {
		success := err == nil
		msg := "登录成功"
		if !success {
			msg = "登录失败"
			if err != nil {
				msg = err.Error()
			}
		}
		if res != nil && res.TenantId != "" {
			tenantId = res.TenantId
		}
		if logErr := LoginLog().Record(ctx, tenantId, req.Username, success, msg); logErr != nil {
			g.Log().Warningf(ctx, "写入登录日志失败: %v", logErr)
		}
	}()

	var user struct {
		Id                 int64       `json:"id"`
		Username           string      `json:"username"`
		Password           string      `json:"password"`
		RealName           string      `json:"real_name"`
		Avatar             string      `json:"avatar"`
		Status             int         `json:"status"`
		TenantId           string      `json:"tenant_id"`
		MustChangePassword bool        `json:"must_change_password"`
		ValidFrom          *gtime.Time `json:"valid_from"`
		ValidUntil         *gtime.Time `json:"valid_until"`
	}

	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		err = dao.AdminUser.Ctx(ctx).
			Fields("id, username, password, real_name, avatar, status, tenant_id, must_change_password, valid_from, valid_until").
			Where(do.AdminUser{Username: req.Username, TenantId: tenantId}).
			Scan(&user)
		if err != nil || user.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
		}

		accountStatus := AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
		if accountStatus != AccountEffectiveStatusActive {
			return accountLoginUnavailableError(accountStatus)
		}
		if locked, reason, lockErr := AuthLock().IsLocked(ctx, tenantId, user.Username, user.Id); lockErr != nil {
			return lockErr
		} else if locked {
			if strings.TrimSpace(reason) == "" {
				reason = "账号已锁定"
			}
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), reason)
		}

		if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
			if recordErr := AuthLock().RecordFailure(ctx, tenantId, user.Username, user.Id); recordErr != nil {
				g.Log().Warningf(ctx, "记录登录失败锁定失败: %v", recordErr)
			}
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
		}

		roleIds, err := roleIdsForUser(ctx, user.TenantId, user.Id)
		if err != nil {
			return err
		}

		sessionId := fmt.Sprintf("%d", utility.GenID())
		accessToken, err := s.generateAccessToken(ctx, user.Id, user.TenantId, user.Username, roleIds, sessionId, user.ValidUntil)
		if err != nil {
			return gerror.NewCode(gcode.New(consts.CodeError, "", nil), "生成 Token 失败")
		}

		roleCodes, err := roleCodesForIds(ctx, user.TenantId, roleIds)
		if err != nil {
			return err
		}

		// 保存在线会话到 Redis
		if r := ghttp.RequestFromCtx(ctx); r != nil {
			if saveErr := Online().SaveSession(ctx, user.TenantId, user.Id, sessionId, user.Username, user.RealName, r.GetClientIp(), r.UserAgent(), user.ValidUntil); saveErr != nil {
				g.Log().Warningf(ctx, "保存在线会话失败: %v", saveErr)
			}
		}

		res = &v1.LoginRes{
			UserId:             user.Id,
			TenantId:           user.TenantId,
			Username:           user.Username,
			RealName:           user.RealName,
			Avatar:             user.Avatar,
			Roles:              roleCodes,
			AccessToken:        accessToken,
			MustChangePassword: user.MustChangePassword,
			SessionId:          sessionId,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}
	return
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

	userId := claims.Subject
	tenantId := ""
	if len(claims.Audience) > 0 {
		tenantId = claims.Audience[0]
	}
	tenantId = normalizeTenantId(tenantId)
	sessionId := claims.ID
	if sessionId == "" {
		return "", authSessionExpiredError()
	}

	var user struct {
		Id         int64       `json:"id"`
		Username   string      `json:"username"`
		Status     int         `json:"status"`
		ValidFrom  *gtime.Time `json:"valid_from"`
		ValidUntil *gtime.Time `json:"valid_until"`
	}

	var token string
	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		err = dao.AdminUser.Ctx(ctx).
			Fields("id, username, status, valid_from, valid_until").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&user)
		if err != nil || user.Id == 0 {
			return authSessionExpiredError()
		}

		accountStatus := AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
		if accountStatus != AccountEffectiveStatusActive {
			if removeErr := Online().RemoveSession(ctx, tenantId, user.Id); removeErr != nil {
				g.Log().Warningf(ctx, "清理失效账号会话失败: %v", removeErr)
			}
			return accountSessionUnavailableError(accountStatus)
		}
		if !Online().MatchSession(ctx, tenantId, user.Id, sessionId) {
			return authSessionExpiredError()
		}

		refreshRoleIds, roleErr := roleIdsForUser(ctx, tenantId, user.Id)
		if roleErr != nil {
			return roleErr
		}

		token, err = s.generateAccessToken(ctx, user.Id, tenantId, user.Username, refreshRoleIds, sessionId, user.ValidUntil)
		return err
	})
	return token, err
}

func (s *sAuth) generateAccessToken(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string, validUntil *gtime.Time) (string, error) {
	minutes := Config().RuntimeIntForTenant(ctx, tenantId, "auth.accessTokenExpireMinutes", "", 120)
	if minutes <= 0 {
		minutes = 120
	}
	expireSeconds := capAccountLifetimeSeconds(minutes*60, validUntil)
	if expireSeconds <= 0 {
		return "", accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}
	return utility.GenerateAccessTokenWithExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, expireSeconds)
}

func (s *sAuth) GenerateRefreshToken(ctx context.Context, userId int64, tenantId, sessionId string) (token string, maxAge int, err error) {
	var user struct {
		Id         int64       `json:"id"`
		Status     int         `json:"status"`
		ValidFrom  *gtime.Time `json:"valid_from"`
		ValidUntil *gtime.Time `json:"valid_until"`
	}
	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		return dao.AdminUser.Ctx(ctx).
			Fields("id, status, valid_from, valid_until").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&user)
	})
	if err != nil {
		return "", 0, err
	}
	if user.Id == 0 {
		return "", 0, authSessionExpiredError()
	}
	accountStatus := AccountEffectiveStatusAt(time.Now(), user.Status, user.ValidFrom, user.ValidUntil)
	if accountStatus != AccountEffectiveStatusActive {
		return "", 0, accountSessionUnavailableError(accountStatus)
	}
	maxAge = capAccountLifetimeSeconds(s.RefreshTokenMaxAgeSecondsForTenant(ctx, tenantId), user.ValidUntil)
	if maxAge <= 0 {
		return "", 0, accountSessionUnavailableError(AccountEffectiveStatusExpired)
	}
	token, err = utility.GenerateRefreshTokenWithExpireSeconds(ctx, userId, tenantId, sessionId, maxAge)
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

func (s *sAuth) RefreshTokenMaxAgeSeconds(ctx context.Context) int {
	return s.RefreshTokenMaxAgeSecondsForTenant(ctx, tenantIdFromContext(ctx))
}

func (s *sAuth) RefreshTokenMaxAgeSecondsForTenant(ctx context.Context, tenantId string) int {
	days := Config().RuntimeIntForTenant(ctx, tenantId, "auth.refreshTokenExpireDays", "", 7)
	if days <= 0 {
		days = 7
	}
	return days * 24 * 60 * 60
}

// GetAccessCodes 获取权限码（从数据库查询真实权限）
func (s *sAuth) GetAccessCodes(ctx context.Context) ([]string, error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	return Menu().GetAccessCodes(ctx, userId)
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
