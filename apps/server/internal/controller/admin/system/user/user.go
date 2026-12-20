package user

import (
	userv1 "vogo/api/admin/system/user/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapUserInfoOutput(output *model.UserInfoOutput) *userv1.GetUserInfoRes {
	return &userv1.GetUserInfoRes{UserId: output.UserId, TenantId: output.TenantId, Username: output.Username, RealName: output.RealName, Avatar: output.Avatar, AvatarExpiresAt: output.AvatarExpiresAt, Roles: output.Roles, HomePath: output.HomePath, Desc: output.Desc, SessionPasswordChangeRequested: output.SessionPasswordChangeRequested, MustChangePassword: output.MustChangePassword, PasswordExpired: output.PasswordExpired, MfaSetupRequired: output.MfaSetupRequired,
		LocalPassword: output.LocalPassword, TenantMaintenance: output.TenantMaintenance, TenantMaintenanceStartedAt: viewtime.Format(output.TenantMaintenanceStartedAt)}
}

func mapUserListInput(req *userv1.GetListReq) *model.UserListInput {
	return &model.UserListInput{Filters: req.Filters, Phone: req.Phone, Email: req.Email, RoleId: req.RoleId, LockedState: req.LockedState, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Username: req.Username, RealName: req.RealName, DeptId: req.DeptId, Status: req.Status}
}

func MapUserListOutput(output *model.UserListOutput) *userv1.GetListRes {
	items := make([]userv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, userv1.Item{IdentitySourceId: item.IdentitySourceId, AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Username: item.Username, RealName: item.RealName, Avatar: item.Avatar, AvatarAttachmentId: item.AvatarAttachmentId, Email: item.Email, Phone: item.Phone, Gender: item.Gender, DeptId: item.DeptId, DeptName: item.DeptName, PostIds: item.PostIds, RoleIds: item.RoleIds, RoleNames: item.RoleNames, PostNames: item.PostNames, LastLoginAt: viewtime.Format(item.LastLoginAt), IsPlatformSuperAdmin: item.IsPlatformSuperAdmin, IsLastPlatformSuperAdmin: item.IsLastPlatformSuperAdmin, DeptScopeIds: item.DeptScopeIds, ValidFrom: viewtime.Format(item.ValidFrom), ValidUntil: viewtime.Format(item.ValidUntil), LockedUntil: viewtime.Format(item.LockedUntil), IsLocked: item.IsLocked, PasswordChangeRequested: item.PasswordChangeRequested, MfaEnabled: item.MfaEnabled, RestoreRenamedFrom: item.RestoreRenamedFrom, RestoreRenamedAt: viewtime.Format(item.RestoreRenamedAt), Status: item.Status, Remark: item.Remark})
	}
	return &userv1.GetListRes{SearchableFields: output.SearchableFields, Items: items, Total: output.Total}
}

func MapUserProfile(profile *model.CurrentUserProfile) *userv1.ProfileRes {
	return &userv1.ProfileRes{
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
		LastLoginAt:      viewtime.Format(profile.LastLoginAt),
		CreatedAt:        viewtime.Format(profile.CreatedAt),
	}
}

func MapMfaStatus(status *model.AccountMfaStatus) *userv1.MfaStatusRes {
	return &userv1.MfaStatusRes{
		Enabled: status.Enabled, Available: status.Available, Required: status.Required,
		EnabledAt: viewtime.Format(status.EnabledAt), RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}
}

func mapUserCreateInput(req *userv1.CreateReq) *model.UserCreateInput {
	return &model.UserCreateInput{Username: req.Username, Password: req.Password, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId, Email: req.Email, Phone: req.Phone, Gender: req.Gender, DeptId: req.DeptId, PostIds: req.PostIds, RoleIds: req.RoleIds, DeptScopeIds: req.DeptScopeIds, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Remark: req.Remark}
}

func mapUserUpdateInput(req *userv1.UpdateReq) *model.UserUpdateInput {
	return &model.UserUpdateInput{Id: req.Id, UserCreateInput: model.UserCreateInput{Username: req.Username, Password: req.Password, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId, Email: req.Email, Phone: req.Phone, Gender: req.Gender, DeptId: req.DeptId, PostIds: req.PostIds, RoleIds: req.RoleIds, DeptScopeIds: req.DeptScopeIds, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Remark: req.Remark}}
}
