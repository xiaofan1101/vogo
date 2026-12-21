package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) SMSVerify(ctx context.Context, req *v1.SMSVerifyReq) (*v1.SMSVerifyRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	out, err := c.memberAuthSvc.SMSVerify(ctx, model.MemberSMSVerifyInput{Auth: a, ChallengeID: req.ChallengeID, Code: req.Code, Verifier: req.Verifier})
	return completeAuth(ctx, out, err)
}
