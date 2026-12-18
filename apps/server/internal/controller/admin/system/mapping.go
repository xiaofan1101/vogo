// Package system contains the admin system controller and its API mappings.
package system

import (
	v1 "vogo/api/admin/system"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapDeptItems(items []model.DeptItem) []v1.DeptItem {
	result := make([]v1.DeptItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DeptItem{IdentitySourceId: item.IdentitySourceId, AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, LeaderUserId: item.LeaderUserId, LeaderUserName: item.LeaderUserName, Status: item.Status, Sort: item.Sort, Remark: item.Remark, Children: mapDeptItems(item.Children)})
	}
	return result
}

func mapDeptEditInput(req *v1.DeptEditReq) *model.DeptEditInput {
	return &model.DeptEditInput{Id: req.Id, Pid: req.Pid, Name: req.Name, LeaderUserId: req.LeaderUserId, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapPostListInput(req *v1.PostListReq) *model.PostListInput {
	return &model.PostListInput{Filters: req.Filters, Code: req.Code, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Status: req.Status}
}

func mapPostListOutput(output *model.PostListOutput) *v1.PostListRes {
	items := make([]v1.PostItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.PostItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return &v1.PostListRes{Items: items, Total: output.Total}
}

func mapPostEditInput(req *v1.PostEditReq) *model.PostEditInput {
	return &model.PostEditInput{Id: req.Id, Name: req.Name, Code: req.Code, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapDictDataListInput(req *v1.DictDataListReq) *model.DictDataListInput {
	return &model.DictDataListInput{Filters: req.Filters, Value: req.Value, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, DictType: req.DictType, Label: req.Label, Status: req.Status}
}

func mapDictDataItems(items []model.DictDataItem) []v1.DictDataItem {
	result := make([]v1.DictDataItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DictDataItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, DictType: item.DictType, Label: item.Label, Value: item.Value, CssClass: item.CssClass, ListClass: item.ListClass, IsDefault: item.IsDefault, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}

func mapDictDataListOutput(output *model.DictDataListOutput) *v1.DictDataListRes {
	return &v1.DictDataListRes{Items: mapDictDataItems(output.Items), Total: output.Total, Builtin: output.Builtin, Inherited: output.Inherited}
}

func mapDictDataEditInput(req *v1.DictDataEditReq) *model.DictDataEditInput {
	return &model.DictDataEditInput{Id: req.Id, DictType: req.DictType, Label: req.Label, Value: req.Value, CssClass: req.CssClass, ListClass: req.ListClass, IsDefault: req.IsDefault, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapNoticeListInput(req *v1.NoticeListReq) *model.NoticeListInput {
	return &model.NoticeListInput{Filters: req.Filters, TargetType: req.TargetType, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Title: req.Title, Type: req.Type, Status: req.Status}
}

func mapNoticeListOutput(output *model.NoticeListOutput) *v1.NoticeListRes {
	items := make([]v1.NoticeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.NoticeItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Title: item.Title, Content: item.Content, Type: item.Type, TargetType: item.TargetType, TargetIds: item.TargetIds, Status: item.Status, Sort: item.Sort, Remark: item.Remark, SourceKind: item.SourceKind, DeliverySettings: v1.NoticeDeliverySettings{Channels: item.DeliverySettings.Channels, SMSTemplateId: item.DeliverySettings.SMSTemplateId, SMSVariables: item.DeliverySettings.SMSVariables}})
	}
	return &v1.NoticeListRes{Items: items, Total: output.Total}
}

func mapNoticeEditInput(req *v1.NoticeEditReq) *model.NoticeEditInput {
	var delivery *model.NoticeDeliverySettings
	if req.DeliverySettings != nil {
		delivery = &model.NoticeDeliverySettings{Channels: req.DeliverySettings.Channels, SMSTemplateId: req.DeliverySettings.SMSTemplateId, SMSVariables: req.DeliverySettings.SMSVariables}
	}
	return &model.NoticeEditInput{DeliverySettings: delivery, Id: req.Id, Title: req.Title, Content: req.Content, Type: req.Type, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapDictTypeListInput(req *v1.DictTypeListReq) *model.DictTypeListInput {
	return &model.DictTypeListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Type: req.Type, Status: req.Status}
}

func mapDictTypeListOutput(output *model.DictTypeListOutput) *v1.DictTypeListRes {
	items := make([]v1.DictTypeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.DictTypeItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Type: item.Type, Status: item.Status, Sort: item.Sort, Remark: item.Remark, IsBuiltin: item.IsBuiltin, Inherited: item.Inherited})
	}
	return &v1.DictTypeListRes{Items: items, Total: output.Total}
}

func mapDictTypeEditInput(req *v1.DictTypeEditReq) *model.DictTypeEditInput {
	return &model.DictTypeEditInput{Id: req.Id, Name: req.Name, Type: req.Type, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapMenuItems(items []model.MenuItem) []v1.MenuItem {
	result := make([]v1.MenuItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.MenuItem{Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Component: item.Component, Redirect: item.Redirect, Meta: v1.MenuMeta{Title: item.Meta.Title, Icon: item.Meta.Icon, HideInMenu: item.Meta.HideInMenu, AffixTab: item.Meta.AffixTab, KeepAlive: item.Meta.KeepAlive, Link: item.Meta.Link, IframeSrc: item.Meta.IframeSrc, AuthCode: item.Meta.AuthCode, Order: item.Meta.Order}, Children: mapMenuItems(item.Children)})
	}
	return result
}

func mapMenuListItems(items []model.MenuListItem) []v1.MenuListItem {
	result := make([]v1.MenuListItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.MenuListItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Title: item.Title, Path: item.Path, Component: item.Component, Icon: item.Icon, Type: item.Type, AuthCode: item.AuthCode, Redirect: item.Redirect, HideInMenu: item.HideInMenu, AffixTab: item.AffixTab, KeepAlive: item.KeepAlive, Link: item.Link, IframeSrc: item.IframeSrc, Status: item.Status, Sort: item.Sort, Remark: item.Remark, PlatformOnly: item.PlatformOnly, TenantBaseline: item.TenantBaseline, Children: mapMenuListItems(item.Children)})
	}
	return result
}

func mapMenuEditInput(req *v1.MenuEditReq) *model.MenuEditInput {
	return &model.MenuEditInput{Id: req.Id, Pid: req.Pid, Name: req.Name, Title: req.Title, Path: req.Path, Component: req.Component, Icon: req.Icon, Type: req.Type, AuthCode: req.AuthCode, Redirect: req.Redirect, HideInMenu: req.HideInMenu, AffixTab: req.AffixTab, KeepAlive: req.KeepAlive, Link: req.Link, IframeSrc: req.IframeSrc, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapRoleListInput(req *v1.RoleListReq) *model.RoleListInput {
	return &model.RoleListInput{Filters: req.Filters, Code: req.Code, DataScope: req.DataScope, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Status: req.Status}
}

func mapRoleListOutput(output *model.RoleListOutput) *v1.RoleListRes {
	items := make([]v1.RoleItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapRoleItem(item))
	}
	return &v1.RoleListRes{Items: items, Total: output.Total}
}

func mapRoleItem(item model.RoleItem) v1.RoleItem {
	return v1.RoleItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, IsBuiltin: item.IsBuiltin, DataScope: item.DataScope, DeptIds: item.DeptIds, FieldPermissions: item.FieldPermissions, APIPermissions: item.APIPermissions, ValidFrom: viewtime.Format(item.ValidFrom), ValidUntil: viewtime.Format(item.ValidUntil), Status: item.Status, Sort: item.Sort, Remark: item.Remark}
}

func mapRoleEditInput(req *v1.RoleProfile) *model.RoleEditInput {
	return &model.RoleEditInput{Id: req.Id, Name: req.Name, Code: req.Code, DataScope: req.DataScope, DeptIds: req.DeptIds, FieldPermissions: req.FieldPermissions, APIPermissions: req.APIPermissions, Version: req.Version, CatalogVersion: req.CatalogVersion, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds}
}

func mapUserInfoOutput(output *model.UserInfoOutput) *v1.GetUserInfoRes {
	return &v1.GetUserInfoRes{UserId: output.UserId, TenantId: output.TenantId, Username: output.Username, RealName: output.RealName, Avatar: output.Avatar, AvatarExpiresAt: output.AvatarExpiresAt, Roles: output.Roles, HomePath: output.HomePath, Desc: output.Desc, SessionPasswordChangeRequested: output.SessionPasswordChangeRequested, MustChangePassword: output.MustChangePassword, PasswordExpired: output.PasswordExpired, MfaSetupRequired: output.MfaSetupRequired,
		LocalPassword: output.LocalPassword, TenantMaintenance: output.TenantMaintenance, TenantMaintenanceStartedAt: viewtime.Format(output.TenantMaintenanceStartedAt)}
}

func mapUserListInput(req *v1.UserListReq) *model.UserListInput {
	return &model.UserListInput{Filters: req.Filters, Phone: req.Phone, Email: req.Email, RoleId: req.RoleId, LockedState: req.LockedState, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Username: req.Username, RealName: req.RealName, DeptId: req.DeptId, Status: req.Status}
}

func mapUserListOutput(output *model.UserListOutput) *v1.UserListRes {
	items := make([]v1.UserItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.UserItem{IdentitySourceId: item.IdentitySourceId, AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Username: item.Username, RealName: item.RealName, Avatar: item.Avatar, AvatarAttachmentId: item.AvatarAttachmentId, Email: item.Email, Phone: item.Phone, Gender: item.Gender, DeptId: item.DeptId, DeptName: item.DeptName, PostIds: item.PostIds, RoleIds: item.RoleIds, RoleNames: item.RoleNames, PostNames: item.PostNames, LastLoginAt: viewtime.Format(item.LastLoginAt), IsPlatformSuperAdmin: item.IsPlatformSuperAdmin, IsLastPlatformSuperAdmin: item.IsLastPlatformSuperAdmin, DeptScopeIds: item.DeptScopeIds, ValidFrom: viewtime.Format(item.ValidFrom), ValidUntil: viewtime.Format(item.ValidUntil), LockedUntil: viewtime.Format(item.LockedUntil), IsLocked: item.IsLocked, PasswordChangeRequested: item.PasswordChangeRequested, MfaEnabled: item.MfaEnabled, RestoreRenamedFrom: item.RestoreRenamedFrom, RestoreRenamedAt: viewtime.Format(item.RestoreRenamedAt), Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return &v1.UserListRes{SearchableFields: output.SearchableFields, Items: items, Total: output.Total}
}

func mapUserProfile(profile *model.CurrentUserProfile) *v1.UserProfileRes {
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
		LastLoginAt:      viewtime.Format(profile.LastLoginAt),
		CreatedAt:        viewtime.Format(profile.CreatedAt),
	}
}

func mapMfaStatus(status *model.AccountMfaStatus) *v1.UserMfaStatusRes {
	return &v1.UserMfaStatusRes{
		Enabled: status.Enabled, Available: status.Available, Required: status.Required,
		EnabledAt: viewtime.Format(status.EnabledAt), RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}
}

func mapUserEditInput(req *v1.UserEditReq) *model.UserEditInput {
	return &model.UserEditInput{Id: req.Id, Username: req.Username, Password: req.Password, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId, Email: req.Email, Phone: req.Phone, Gender: req.Gender, DeptId: req.DeptId, PostIds: req.PostIds, RoleIds: req.RoleIds, DeptScopeIds: req.DeptScopeIds, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapDictTransferTypes(items []model.DictTransferType) []v1.DictTransferType {
	result := make([]v1.DictTransferType, 0, len(items))
	for _, dictionary := range items {
		entries := make([]v1.DictTransferItem, 0, len(dictionary.Items))
		for _, item := range dictionary.Items {
			entries = append(entries, v1.DictTransferItem(item))
		}
		result = append(result, v1.DictTransferType{
			Type: dictionary.Type, Name: dictionary.Name, Status: dictionary.Status,
			Sort: dictionary.Sort, Remark: dictionary.Remark, Items: entries,
		})
	}
	return result
}

func mapDictTransferInput(items []v1.DictTransferType) *model.DictTransfer {
	result := &model.DictTransfer{Dictionaries: make([]model.DictTransferType, 0, len(items))}
	for _, dictionary := range items {
		entries := make([]model.DictTransferItem, 0, len(dictionary.Items))
		for _, item := range dictionary.Items {
			entries = append(entries, model.DictTransferItem(item))
		}
		result.Dictionaries = append(result.Dictionaries, model.DictTransferType{
			Type: dictionary.Type, Name: dictionary.Name, Status: dictionary.Status,
			Sort: dictionary.Sort, Remark: dictionary.Remark, Items: entries,
		})
	}
	return result
}
