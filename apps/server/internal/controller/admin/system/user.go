package system

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/service"
)

var User = cUser{}

type cUser struct{}

// GetUserInfo 获取当前用户信息
func (c *cUser) GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	output, err := service.User().GetUserInfo(ctx, userId)
	if err != nil {
		return nil, err
	}
	return mapUserInfoOutput(output), nil
}

// List 获取用户列表
func (c *cUser) List(ctx context.Context, req *v1.UserListReq) (res *v1.UserListRes, err error) {
	output, err := service.User().List(ctx, mapUserListInput(req))
	if err != nil {
		return nil, err
	}
	return mapUserListOutput(output), nil
}

// Edit 创建或更新用户
func (c *cUser) Edit(ctx context.Context, req *v1.UserEditReq) (res *v1.UserEditRes, err error) {
	err = service.User().Edit(ctx, mapUserEditInput(req))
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

func (c *cUser) ExportCSV(ctx context.Context, req *v1.UserCSVExportReq) (*v1.UserCSVExportRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	download, size, err := service.User().ExportCSV(ctx, model.UserCSVExportInput{
		ActorUserId:         r.GetCtxVar(consts.CtxKeyUserId).Int64(),
		ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64(),
		Username:            req.Username,
		RealName:            req.RealName,
		DeptId:              req.DeptId,
		Status:              req.Status,
		EffectiveStatus:     req.EffectiveStatus,
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = download.Close()
	}()
	r.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", `attachment; filename="users.csv"`)
	r.Response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	return nil, download.WriteResponse(r.Response.RawWriter())
}

func (c *cUser) ImportCSV(ctx context.Context, req *v1.UserCSVImportReq) (*v1.UserCSVImportRes, error) {
	if req.File == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "请选择 CSV 文件")
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := service.User().ImportCSV(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.UserCSVImportRes{Imported: result.Imported, Failed: result.Failed, Errors: result.Errors}, nil
}

// ChangePassword 修改当前用户密码
func (c *cUser) ChangePassword(ctx context.Context, req *v1.UserChangePasswordReq) (res *v1.UserChangePasswordRes, err error) {
	err = service.User().ChangePassword(ctx, req.OldPassword, req.NewPassword)
	return &v1.UserChangePasswordRes{}, err
}

func (c *cUser) GetProfile(ctx context.Context, req *v1.UserProfileReq) (*v1.UserProfileRes, error) {
	profile, err := service.User().GetCurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserProfileRes{
		UserId:   profile.UserId,
		Username: profile.Username,
		RealName: profile.RealName,
		Avatar:   profile.Avatar,
		Email:    profile.Email,
		Phone:    profile.Phone,
		Gender:   profile.Gender,
	}, nil
}

func (c *cUser) UpdateProfile(ctx context.Context, req *v1.UserProfileUpdateReq) (*v1.UserProfileUpdateRes, error) {
	err := service.User().UpdateCurrentProfile(ctx, model.UpdateCurrentUserProfileInput{
		RealName: req.RealName,
		Avatar:   req.Avatar,
		Email:    req.Email,
		Phone:    req.Phone,
		Gender:   req.Gender,
	})
	return &v1.UserProfileUpdateRes{}, err
}

func (c *cUser) GetNotificationPreferences(ctx context.Context, req *v1.NotificationPreferencesReq) (*v1.NotificationPreferencesRes, error) {
	preferences, err := service.User().GetNotificationPreferences(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.NotificationPreferencesRes{
		AccountSecurity: preferences.AccountSecurity,
		SystemMessage:   preferences.SystemMessage,
		TodoTask:        preferences.TodoTask,
	}, nil
}

func (c *cUser) UpdateNotificationPreferences(ctx context.Context, req *v1.NotificationPreferencesUpdateReq) (*v1.NotificationPreferencesUpdateRes, error) {
	err := service.User().UpdateNotificationPreferences(ctx, model.NotificationPreferences{
		AccountSecurity: req.AccountSecurity,
		SystemMessage:   req.SystemMessage,
		TodoTask:        req.TodoTask,
	})
	return &v1.NotificationPreferencesUpdateRes{}, err
}
