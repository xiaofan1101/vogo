package member

import (
	memberv1 "vogo/api/admin/member/member/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapMemberListInput(req *memberv1.GetListReq) *model.MemberListInput {
	return &model.MemberListInput{Filters: req.Filters, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, LevelId: req.LevelId, GroupId: req.GroupId}
}

func mapMemberListOutput(output *model.MemberListOutput) *memberv1.GetListRes {
	items := make([]memberv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, memberv1.Item{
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
	return &memberv1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped, SearchableFields: output.SearchableFields}
}

func mapMemberCreateInput(req *memberv1.CreateReq) *model.MemberCreateInput {
	return &model.MemberCreateInput{
		Username: req.Username, Phone: req.Phone, Email: req.Email, Password: req.Password,
		Nickname: req.Nickname, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId,
		Gender: req.Gender, Birthday: req.Birthday, LevelId: req.LevelId, GroupId: req.GroupId, Status: req.Status, Remark: req.Remark,
	}
}

func mapMemberUpdateInput(req *memberv1.UpdateReq) *model.MemberUpdateInput {
	return &model.MemberUpdateInput{Id: req.Id, MemberCreateInput: model.MemberCreateInput{Username: req.Username, Phone: req.Phone, Email: req.Email, Password: req.Password, Nickname: req.Nickname, RealName: req.RealName, AvatarAttachmentId: req.AvatarAttachmentId, Gender: req.Gender, Birthday: req.Birthday, LevelId: req.LevelId, GroupId: req.GroupId, Status: req.Status, Remark: req.Remark}}
}

func mapMemberAvatarUploadInput(req *memberv1.AvatarUploadReq) *model.MemberAvatarUploadInput {
	input := &model.MemberAvatarUploadInput{}
	if req != nil && req.File != nil {
		input.File = req.File.FileHeader
	}
	return input
}
