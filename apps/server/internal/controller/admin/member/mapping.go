package member

import (
	v1 "vogo/api/admin/member"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapMemberListInput(req *v1.TenantMemberListReq) *model.MemberListInput {
	return &model.MemberListInput{Filters: req.Filters, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, LevelId: req.LevelId, GroupId: req.GroupId}
}

func mapMemberListOutput(output *model.MemberListOutput) *v1.TenantMemberListRes {
	items := make([]v1.TenantMemberItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, UserId: item.UserId, Username: item.Username, Phone: item.Phone, Email: item.Email, EmailVerified: item.EmailVerified,
			MfaEnabled: item.MfaEnabled, HasLocalPassword: item.HasLocalPassword,
			PasswordChangeRequested: item.PasswordChangeRequested,
			IsLocked:                item.IsLocked, LockedUntil: viewtime.Format(item.LockedUntil),
			ValidFrom: viewtime.Format(item.ValidFrom), ValidUntil: viewtime.Format(item.ValidUntil),
			Nickname: item.Nickname, RealName: item.RealName, AvatarAttachmentId: item.AvatarAttachmentId,
			AvatarUrl: item.AvatarUrl, Gender: item.Gender, Birthday: item.Birthday, LevelId: item.LevelId,
			LevelName: item.LevelName, GroupId: item.GroupId, GroupName: item.GroupName, Points: item.Points, Balance: item.Balance, Status: item.Status, RegisterAt: viewtime.Format(item.RegisterAt),
			RegisterIp: item.RegisterIp, LastLoginAt: viewtime.Format(item.LastLoginAt), Remark: item.Remark,
			TermsVersion: item.TermsVersion, PrivacyVersion: item.PrivacyVersion, LegalAcceptedAt: viewtime.Format(item.LegalAcceptedAt),
		})
	}
	return &v1.TenantMemberListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped, SearchableFields: output.SearchableFields}
}

func mapMemberEditInput(req *v1.TenantMemberEditReq) *model.MemberEditInput {
	return &model.MemberEditInput{
		Id: req.Id, Username: req.Username, Phone: req.Phone, Email: req.Email, Password: req.Password,
		Nickname: req.Nickname, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId,
		Gender: req.Gender, Birthday: req.Birthday, LevelId: req.LevelId, GroupId: req.GroupId, Status: req.Status, Remark: req.Remark,
	}
}

func mapMemberAvatarUploadInput(req *v1.TenantMemberAvatarUploadReq) *model.MemberAvatarUploadInput {
	input := &model.MemberAvatarUploadInput{}
	if req != nil && req.File != nil {
		input.File = req.File.FileHeader
	}
	return input
}

func mapMemberLevelListInput(req *v1.TenantMemberLevelListReq) *model.MemberLevelListInput {
	return &model.MemberLevelListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}
}

func mapMemberLevelListOutput(output *model.MemberLevelListOutput) *v1.TenantMemberLevelListRes {
	items := make([]v1.TenantMemberLevelItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberLevelItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, PointsMin: item.PointsMin, Discount: item.Discount, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return &v1.TenantMemberLevelListRes{Items: items, Total: output.Total}
}

func mapMemberLevelEditInput(req *v1.TenantMemberLevelEditReq) *model.MemberLevelEditInput {
	return &model.MemberLevelEditInput{Id: req.Id, Name: req.Name, Code: req.Code, PointsMin: req.PointsMin, Discount: req.Discount, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapMemberPointsAdjustInput(req *v1.TenantMemberPointsAdjustReq) *model.MemberPointsAdjustInput {
	return &model.MemberPointsAdjustInput{RequestID: req.RequestID, MemberId: req.MemberId, Points: req.Points, Reason: req.Reason}
}

func mapMemberPointsLogListInput(req *v1.TenantMemberPointsLogListReq) *model.MemberPointsLogListInput {
	return &model.MemberPointsLogListInput{Filters: req.Filters, Username: req.Username, ChangeType: req.ChangeType, Reason: req.Reason, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, MemberId: req.MemberId}
}

func mapMemberPointsLogListOutput(output *model.MemberPointsLogListOutput) *v1.TenantMemberPointsLogListRes {
	items := make([]v1.TenantMemberPointsLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberPointsLogItem{Id: item.Id, MemberId: item.MemberId, Username: item.Username, ChangeType: item.ChangeType, Points: item.Points, Balance: item.Balance, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.TenantMemberPointsLogListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}

func mapMemberLoginLogListInput(req *v1.TenantMemberLoginLogListReq) *model.MemberLoginLogListInput {
	return &model.MemberLoginLogListInput{Filters: req.Filters, Ip: req.Ip, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Success: req.Success}
}

func mapMemberLoginLogListOutput(output *model.MemberLoginLogListOutput) *v1.TenantMemberLoginLogListRes {
	items := make([]v1.TenantMemberLoginLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberLoginLogItem{Id: item.Id, MemberId: item.MemberId, Username: item.Username, Ip: item.Ip, UserAgent: item.UserAgent, Success: item.Success, Message: item.Message, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.TenantMemberLoginLogListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}
}
