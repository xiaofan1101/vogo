package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) UpdateProfile(ctx context.Context, req *v1.UpdateProfileReq) (*v1.UpdateProfileRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	err = c.memberSvc.PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth,
		Nickname: req.Nickname, RealName: req.RealName,
		AvatarAttachmentId: req.AvatarAttachmentId, Gender: req.Gender, Birthday: req.Birthday})
	return &v1.UpdateProfileRes{}, err
}
