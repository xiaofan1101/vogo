package member

import (
	v1 "vogo/api/api/member/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapPortalMemberRegisterInput(req *v1.PortalMemberRegisterReq, host string) *model.MemberPortalRegisterInput {
	return &model.MemberPortalRegisterInput{
		TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password,
		Nickname: req.Nickname, RealName: req.RealName, Birthday: req.Birthday,
		Agreed: req.Agreed, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion,
	}
}
func mapPortalMemberLoginInput(req *v1.PortalMemberLoginReq, host string) *model.MemberPortalLoginInput {
	return &model.MemberPortalLoginInput{TenantId: req.TenantId, Host: host, Username: req.Username, Password: req.Password, CaptchaId: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer}
}
func mapPortalMemberLoginOutput(output *model.MemberPortalLoginOutput) *v1.PortalMemberLoginRes {
	return &v1.PortalMemberLoginRes{
		AccessToken: output.AccessToken, TenantId: output.TenantId, MemberId: output.MemberId,
		UserId: output.UserId, Username: output.Username, Nickname: output.Nickname, Restored: output.Restored,
		MfaRequired: output.MfaRequired, MfaTicket: output.MfaTicket,
	}
}
func mapPortalMemberProfileOutput(output *model.MemberPortalProfileOutput) *v1.PortalMemberProfileRes {
	return &v1.PortalMemberProfileRes{
		Id: output.Id, TenantId: output.TenantId, UserId: output.UserId, Username: output.Username,
		Phone: output.Phone, Email: output.Email, EmailVerified: output.EmailVerified, EmailChangeAvailable: output.EmailChangeAvailable,
		Nickname: output.Nickname, RealName: output.RealName,
		AvatarAttachmentId: output.AvatarAttachmentId, AvatarUrl: output.AvatarUrl,
		Gender: output.Gender, Birthday: output.Birthday, LevelId: output.LevelId, GroupId: output.GroupId,
		Points: output.Points, Balance: output.Balance, Status: output.Status, RegisterAt: viewtime.Format(output.RegisterAt), RegisterIp: output.RegisterIp,
		DeletedRetentionYears: output.DeletedRetentionYears, TenantInMaintenance: output.TenantInMaintenance,
	}
}
