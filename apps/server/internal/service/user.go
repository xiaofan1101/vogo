package service

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sUser struct{}

var userService = &sUser{}

func User() *sUser {
	return userService
}

// GetUserInfo 获取当前用户信息
func (s *sUser) GetUserInfo(ctx context.Context, userId int64) (res *v1.GetUserInfoRes, err error) {
	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		RealName string `json:"real_name"`
		Avatar   string `json:"avatar"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, real_name, avatar FROM shared.admin_user WHERE id = $1 AND deleted_at IS NULL",
		userId,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}

	roles := []string{"admin"}

	return &v1.GetUserInfoRes{
		UserId:   user.Id,
		Username: user.Username,
		RealName: user.RealName,
		Avatar:   user.Avatar,
		Roles:    roles,
		HomePath: "/dashboard/analytics",
		Desc:     "",
	}, nil
}
