package system

import (
	"context"
	"mime/multipart"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

var User = cUser{}

type cUser struct{}

// GetUserInfo 获取当前用户信息
func (c *cUser) GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	output, err := systemservice.User().GetUserInfo(ctx, userId)
	if err != nil {
		return nil, err
	}
	return mapUserInfoOutput(output), nil
}

// List 获取用户列表
func (c *cUser) List(ctx context.Context, req *v1.UserListReq) (res *v1.UserListRes, err error) {
	output, err := systemservice.User().List(ctx, mapUserListInput(req))
	if err != nil {
		return nil, err
	}
	return mapUserListOutput(output), nil
}

// Edit 创建或更新用户
func (c *cUser) Edit(ctx context.Context, req *v1.UserEditReq) (res *v1.UserEditRes, err error) {
	err = systemservice.User().Edit(ctx, mapUserEditInput(req))
	return &v1.UserEditRes{}, err
}

// Delete 删除用户
func (c *cUser) Delete(ctx context.Context, req *v1.UserDeleteReq) (res *v1.UserDeleteRes, err error) {
	err = systemservice.User().Delete(ctx, req.Ids)
	return &v1.UserDeleteRes{}, err
}

// SetStatus 修改用户状态
func (c *cUser) SetStatus(ctx context.Context, req *v1.UserStatusReq) (res *v1.UserStatusRes, err error) {
	err = systemservice.User().SetStatus(ctx, req.Ids, req.Status)
	return &v1.UserStatusRes{}, err
}

// ResetPassword 重置密码
func (c *cUser) ResetPassword(ctx context.Context, req *v1.UserResetPasswordReq) (res *v1.UserResetPasswordRes, err error) {
	err = systemservice.User().ResetPassword(ctx, req.Ids, req.Password)
	return &v1.UserResetPasswordRes{}, err
}

// SetDept 批量调整用户部门
func (c *cUser) SetDept(ctx context.Context, req *v1.UserDeptReq) (res *v1.UserDeptRes, err error) {
	err = systemservice.User().SetDept(ctx, req.Ids, req.DeptId)
	return &v1.UserDeptRes{}, err
}

// Lock 手动锁定用户
func (c *cUser) Lock(ctx context.Context, req *v1.UserLockReq) (res *v1.UserLockRes, err error) {
	err = systemservice.User().Lock(ctx, req.Id, req.LockedUntil)
	return &v1.UserLockRes{}, err
}

// Unlock 解除用户登录锁定
func (c *cUser) Unlock(ctx context.Context, req *v1.UserUnlockReq) (res *v1.UserUnlockRes, err error) {
	err = systemservice.User().Unlock(ctx, req.Id)
	return &v1.UserUnlockRes{}, err
}

func (c *cUser) ImportCSV(ctx context.Context, req *v1.UserCSVImportReq) (*v1.UserCSVImportRes, error) {
	if req.File == nil {
		return nil, inputerror.New(consts.CodeParamMissing, "user.import_file_required")
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := systemservice.User().ImportCSV(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.UserCSVImportRes{Imported: result.Imported, Failed: result.Failed, Errors: result.Errors}, nil
}

// ChangePassword 修改当前用户密码
func (c *cUser) ChangePassword(ctx context.Context, req *v1.UserChangePasswordReq) (res *v1.UserChangePasswordRes, err error) {
	err = systemservice.User().ChangePassword(ctx, req.OldPassword, req.NewPassword)
	return &v1.UserChangePasswordRes{}, err
}

func (c *cUser) GetProfile(ctx context.Context, req *v1.UserProfileReq) (*v1.UserProfileRes, error) {
	profile, err := systemservice.User().GetCurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserProfileRes{
		IdentitySourceId: profile.IdentitySourceId,
		UserId:           profile.UserId,
		Username:         profile.Username,
		RealName:         profile.RealName,
		Email:            profile.Email,
		Phone:            profile.Phone,
		Gender:           profile.Gender,
		DeptName:         profile.DeptName,
		PostNames:        profile.PostNames,
		RoleNames:        profile.RoleNames,
		LastLoginAt:      profile.LastLoginAt,
		CreatedAt:        profile.CreatedAt,
	}, nil
}

// UploadAvatar 上传头像图片；个人中心和用户管理都先上传，再分别设置或保存。
func (c *cUser) UploadAvatar(ctx context.Context, req *v1.UserAvatarUploadReq) (*v1.UserAvatarUploadRes, error) {
	var file *multipart.FileHeader
	if req.File != nil {
		file = req.File.FileHeader
	}
	output, err := systemservice.User().UploadAvatar(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.UserAvatarUploadRes{AttachmentId: output.AttachmentId, Url: output.URL, ExpiresAt: output.ExpiresAt}, nil
}

// SetProfileAvatar 设置当前账号的头像。
func (c *cUser) SetProfileAvatar(ctx context.Context, req *v1.UserProfileAvatarReq) (*v1.UserProfileAvatarRes, error) {
	return &v1.UserProfileAvatarRes{}, systemservice.User().SetCurrentAvatar(ctx, req.AvatarAttachmentId)
}

func (c *cUser) UpdateProfile(ctx context.Context, req *v1.UserProfileUpdateReq) (*v1.UserProfileUpdateRes, error) {
	err := systemservice.User().UpdateCurrentProfile(ctx, model.UpdateCurrentUserProfileInput{
		RealName: req.RealName,
		Email:    req.Email,
		Phone:    req.Phone,
		Gender:   req.Gender,
	})
	return &v1.UserProfileUpdateRes{}, err
}

func (c *cUser) GetNotificationPreferences(ctx context.Context, req *v1.NotificationPreferencesReq) (*v1.NotificationPreferencesRes, error) {
	preferences, err := systemservice.User().GetNotificationPreferences(ctx)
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
	err := systemservice.User().UpdateNotificationPreferences(ctx, model.NotificationPreferences{
		AccountSecurity: req.AccountSecurity,
		SystemMessage:   req.SystemMessage,
		TodoTask:        req.TodoTask,
	})
	return &v1.NotificationPreferencesUpdateRes{}, err
}

func (c *cUser) GetPreferences(ctx context.Context, req *v1.UserPreferencesReq) (*v1.UserPreferencesRes, error) {
	preferences, err := systemservice.User().GetPreferences(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserPreferencesRes{Preferences: preferences}, nil
}

func (c *cUser) SavePreferences(ctx context.Context, req *v1.UserPreferencesSaveReq) (*v1.UserPreferencesSaveRes, error) {
	return &v1.UserPreferencesSaveRes{}, systemservice.User().SavePreferences(ctx, req.Preferences)
}
