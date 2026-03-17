package service

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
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

// Login 用户登录
func (s *sAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		Password string `json:"password"`
		RealName string `json:"real_name"`
		Avatar   string `json:"avatar"`
		Status   int    `json:"status"`
		TenantId string `json:"tenant_id"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, password, real_name, avatar, status, tenant_id FROM shared.admin_user WHERE username = $1 AND deleted_at IS NULL",
		req.Username,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}

	if user.Status != consts.StatusEnabled {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户已被禁用")
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}

	roleIds := []int64{}
	accessToken, err := utility.GenerateAccessToken(ctx, user.Id, user.TenantId, user.Username, roleIds)
	if err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeError, "", nil), "生成 Token 失败")
	}

	roles := []string{"admin"}

	res = &v1.LoginRes{
		UserId:      user.Id,
		Username:    user.Username,
		RealName:    user.RealName,
		Avatar:      user.Avatar,
		Roles:       roles,
		AccessToken: accessToken,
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

	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		Status   int    `json:"status"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, status FROM shared.admin_user WHERE id = $1 AND deleted_at IS NULL",
		userId,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return "", gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}

	if user.Status != consts.StatusEnabled {
		return "", gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户已被禁用")
	}

	roleIds := []int64{}
	return utility.GenerateAccessToken(ctx, user.Id, tenantId, user.Username, roleIds)
}

// GetAccessCodes 获取权限码
func (s *sAuth) GetAccessCodes(ctx context.Context) ([]string, error) {
	return []string{"AC_100100", "AC_100110", "AC_100120", "AC_100010"}, nil
}

// HashPassword 对密码进行 bcrypt 哈希
func (s *sAuth) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
