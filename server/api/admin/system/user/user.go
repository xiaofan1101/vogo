// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

type IUserV1 interface {
	AvatarUpload(ctx context.Context, req *v1.AvatarUploadReq) (res *v1.AvatarUploadRes, err error)
	ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	CSVImport(ctx context.Context, req *v1.CSVImportReq) (res *v1.CSVImportRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Dept(ctx context.Context, req *v1.DeptReq) (res *v1.DeptRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error)
	Lock(ctx context.Context, req *v1.LockReq) (res *v1.LockRes, err error)
	ManageSecurity(ctx context.Context, req *v1.ManageSecurityReq) (res *v1.ManageSecurityRes, err error)
	MfaDisable(ctx context.Context, req *v1.MfaDisableReq) (res *v1.MfaDisableRes, err error)
	MfaEnable(ctx context.Context, req *v1.MfaEnableReq) (res *v1.MfaEnableRes, err error)
	MfaRecoveryCodes(ctx context.Context, req *v1.MfaRecoveryCodesReq) (res *v1.MfaRecoveryCodesRes, err error)
	MfaReset(ctx context.Context, req *v1.MfaResetReq) (res *v1.MfaResetRes, err error)
	MfaSetup(ctx context.Context, req *v1.MfaSetupReq) (res *v1.MfaSetupRes, err error)
	MfaStatus(ctx context.Context, req *v1.MfaStatusReq) (res *v1.MfaStatusRes, err error)
	NotificationPreferences(ctx context.Context, req *v1.NotificationPreferencesReq) (res *v1.NotificationPreferencesRes, err error)
	NotificationPreferencesUpdate(ctx context.Context, req *v1.NotificationPreferencesUpdateReq) (res *v1.NotificationPreferencesUpdateRes, err error)
	PasswordChangeRequest(ctx context.Context, req *v1.PasswordChangeRequestReq) (res *v1.PasswordChangeRequestRes, err error)
	Profile(ctx context.Context, req *v1.ProfileReq) (res *v1.ProfileRes, err error)
	ProfileAvatar(ctx context.Context, req *v1.ProfileAvatarReq) (res *v1.ProfileAvatarRes, err error)
	ProfileUpdate(ctx context.Context, req *v1.ProfileUpdateReq) (res *v1.ProfileUpdateRes, err error)
	ResetPassword(ctx context.Context, req *v1.ResetPasswordReq) (res *v1.ResetPasswordRes, err error)
	RestoreRenameHandled(ctx context.Context, req *v1.RestoreRenameHandledReq) (res *v1.RestoreRenameHandledRes, err error)
	Security(ctx context.Context, req *v1.SecurityReq) (res *v1.SecurityRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Unlock(ctx context.Context, req *v1.UnlockReq) (res *v1.UnlockRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	VerifyContact(ctx context.Context, req *v1.VerifyContactReq) (res *v1.VerifyContactRes, err error)
}
