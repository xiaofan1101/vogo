package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) SMSRegister(ctx context.Context, req *v1.SMSRegisterReq) (*v1.SMSRegisterRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, false)
	if err != nil {
		return nil, err
	}
	_ = a

	out, err := c.memberAuthSvc.SMSRegister(ctx, model.MemberSMSConfirmInput{Auth: a, ChallengeID: req.ChallengeID, Grant: req.Grant, Verifier: req.Verifier, Confirm: req.Confirm, TermsVersion: req.TermsVersion, PrivacyVersion: req.PrivacyVersion})
	return completeAuth(ctx, out, err)
}
