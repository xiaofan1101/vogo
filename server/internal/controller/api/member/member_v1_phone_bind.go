package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) PhoneBind(ctx context.Context, req *v1.PhoneBindReq) (*v1.PhoneBindRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	_ = a

	err = c.memberAuthSvc.PhoneChange(ctx, model.MemberCredentialInput{Auth: a, Grant: req.Grant, Action: "bind_phone", NewGrant: req.NewGrant, PhoneChallengeID: req.ChallengeID})
	return &v1.AuthEmptyRes{}, err
}
