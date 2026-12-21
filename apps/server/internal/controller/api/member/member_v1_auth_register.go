package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) AuthRegister(ctx context.Context, req *v1.AuthRegisterReq) (*v1.AuthRegisterRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	out, err := c.memberAuthSvc.Complete(ctx, model.MemberAuthCompleteInput{Auth: a, Ticket: req.Ticket, Verifier: req.Verifier, Origin: memberOrigin(ctx), Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion})
	return completeAuth(ctx, out, err)
}
