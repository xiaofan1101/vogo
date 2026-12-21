package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) MfaVerify(ctx context.Context, req *v1.MfaVerifyReq) (*v1.MfaVerifyRes, error) {
	if _, _, err := c.memberBoundary(ctx, false, true, false); err != nil {
		return nil, err
	}
	out, err := c.memberAuthSvc.VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: req.Ticket, Code: req.Code})
	return completeAuth(ctx, out, err)
}
