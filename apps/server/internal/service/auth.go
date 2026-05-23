package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"golang.org/x/crypto/bcrypt"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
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
		Id                 int64  `json:"id"`
		Username           string `json:"username"`
		Password           string `json:"password"`
		RealName           string `json:"real_name"`
		Avatar             string `json:"avatar"`
		Status             int    `json:"status"`
		TenantId           string `json:"tenant_id"`
		MustChangePassword bool   `json:"must_change_password"`
	}

	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		err = g.DB().Ctx(ctx).Raw(
			"SELECT id, username, password, real_name, avatar, status, tenant_id, must_change_password FROM admin_user WHERE username = $1 AND tenant_id = $2 AND deleted_at IS NULL",
			req.Username, tenantId,
		).Scan(&user)
		if err != nil || user.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
		}

		if user.Status != consts.StatusEnabled {
			return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户已被禁用")
		}
		if locked, reason, lockErr := Security().IsAccountLocked(ctx, tenantId, user.Username, user.Id); lockErr != nil {
			return lockErr
		} else if locked {
			if strings.TrimSpace(reason) == "" {
				reason = "账号已被风控锁定"
			}
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), reason)
		}

		if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
			if recordErr := Security().RecordLoginFailure(ctx, tenantId, user.Username, user.Id); recordErr != nil {
				g.Log().Warningf(ctx, "记录登录失败风控失败: %v", recordErr)
			}
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
		}

		// 查询用户角色ID
		roleIdVals, _ := g.DB().Ctx(ctx).Raw(
			"SELECT role_id FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2",
			user.Id, user.TenantId,
		).Array()
		roleIds := make([]int64, 0, len(roleIdVals))
		for _, v := range roleIdVals {
			roleIds = append(roleIds, v.Int64())
		}

		sessionId := fmt.Sprintf("%d", utility.GenID())
		accessToken, err := s.generateAccessToken(ctx, user.Id, user.TenantId, user.Username, roleIds, sessionId)
		if err != nil {
			return gerror.NewCode(gcode.New(consts.CodeError, "", nil), "生成 Token 失败")
		}

		// 查询用户角色编码
		roleCodeVals, _ := g.DB().Ctx(ctx).Raw(
			`SELECT r.code FROM admin_role r
			INNER JOIN admin_user_role ur ON ur.role_id = r.id
			WHERE ur.user_id = $1 AND ur.tenant_id = $2 AND r.status = 1 AND r.deleted_at IS NULL`,
			user.Id, user.TenantId,
		).Array()
		roleCodes := make([]string, 0, len(roleCodeVals))
		for _, v := range roleCodeVals {
			roleCodes = append(roleCodes, v.String())
		}

		// 保存在线会话到 Redis
		if r := ghttp.RequestFromCtx(ctx); r != nil {
			if saveErr := Online().SaveSession(ctx, user.TenantId, user.Id, sessionId, user.Username, user.RealName, r.GetClientIp(), r.UserAgent()); saveErr != nil {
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
		Id       int64  `json:"id"`
		Username string `json:"username"`
		Status   int    `json:"status"`
	}

	var token string
	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		err = g.DB().Ctx(ctx).Raw(
			"SELECT id, username, status FROM admin_user WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
			userId, tenantId,
		).Scan(&user)
		if err != nil || user.Id == 0 {
			return authSessionExpiredError()
		}

		if user.Status != consts.StatusEnabled {
			return authSessionExpiredError()
		}
		if !Online().MatchSession(ctx, tenantId, user.Id, sessionId) {
			return authSessionExpiredError()
		}

		// 查询用户角色ID
		refreshRoleVals, _ := g.DB().Ctx(ctx).Raw(
			"SELECT role_id FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2",
			user.Id, tenantId,
		).Array()
		refreshRoleIds := make([]int64, 0, len(refreshRoleVals))
		for _, v := range refreshRoleVals {
			refreshRoleIds = append(refreshRoleIds, v.Int64())
		}

		token, err = s.generateAccessToken(ctx, user.Id, tenantId, user.Username, refreshRoleIds, sessionId)
		return err
	})
	return token, err
}

func (s *sAuth) generateAccessToken(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string) (string, error) {
	minutes := Config().RuntimeIntForTenant(ctx, tenantId, "auth.accessTokenExpireMinutes", "", 120)
	if minutes <= 0 {
		minutes = 120
	}
	return utility.GenerateAccessTokenWithExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, minutes*60)
}

func (s *sAuth) GenerateRefreshToken(ctx context.Context, userId int64, tenantId, sessionId string) (string, error) {
	return utility.GenerateRefreshTokenWithExpireSeconds(ctx, userId, tenantId, sessionId, s.RefreshTokenMaxAgeSecondsForTenant(ctx, tenantId))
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
