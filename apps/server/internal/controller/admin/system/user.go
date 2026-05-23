package system

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/service"
)

var User = cUser{}

type cUser struct{}

// GetUserInfo 获取当前用户信息
func (c *cUser) GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	return service.User().GetUserInfo(ctx, userId)
}

// List 获取用户列表
func (c *cUser) List(ctx context.Context, req *v1.UserListReq) (res *v1.UserListRes, err error) {
	return service.User().List(ctx, req)
}

// Edit 创建或更新用户
func (c *cUser) Edit(ctx context.Context, req *v1.UserEditReq) (res *v1.UserEditRes, err error) {
	err = service.User().Edit(ctx, req)
	return &v1.UserEditRes{}, err
}

// Delete 删除用户
func (c *cUser) Delete(ctx context.Context, req *v1.UserDeleteReq) (res *v1.UserDeleteRes, err error) {
	err = service.User().Delete(ctx, req.Ids)
	return &v1.UserDeleteRes{}, err
}

// SetStatus 修改用户状态
func (c *cUser) SetStatus(ctx context.Context, req *v1.UserStatusReq) (res *v1.UserStatusRes, err error) {
	err = service.User().SetStatus(ctx, req.Id, req.Status)
	return &v1.UserStatusRes{}, err
}

// ResetPassword 重置密码
func (c *cUser) ResetPassword(ctx context.Context, req *v1.UserResetPasswordReq) (res *v1.UserResetPasswordRes, err error) {
	err = service.User().ResetPassword(ctx, req.Id, req.Password)
	return &v1.UserResetPasswordRes{}, err
}

// ChangePassword 修改当前用户密码
func (c *cUser) ChangePassword(ctx context.Context, req *v1.UserChangePasswordReq) (res *v1.UserChangePasswordRes, err error) {
	err = service.User().ChangePassword(ctx, req.OldPassword, req.NewPassword)
	return &v1.UserChangePasswordRes{}, err
}
