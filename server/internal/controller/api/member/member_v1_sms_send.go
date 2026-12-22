package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) SMSSend(ctx context.Context, req *v1.SMSSendReq) (*v1.SMSSendRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	return mapSMSSend(c.memberAuthSvc.SMSSend(ctx, model.MemberSMSSendInput{Auth: a, Phone: req.Phone, Purpose: req.Purpose, Action: req.Action, RequestID: req.RequestID, Challenge: req.Challenge}))
}
