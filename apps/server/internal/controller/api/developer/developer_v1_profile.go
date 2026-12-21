package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Profile(ctx context.Context, req *v1.ProfileReq) (*v1.ProfileRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperProfile(ctx, caller)
	if err != nil {
		return nil, err
	}
	return &v1.ProfileRes{Exists: out.Exists, DisplayName: out.DisplayName, ContactName: out.ContactName, Website: out.Website, Status: out.Status,
		AgreementVersion: out.AgreementVersion, CurrentAgreementVersion: out.CurrentAgreementVersion, Email: out.Email, EmailVerified: out.EmailVerified,
		MaxTokenDays: out.MaxTokenDays}, nil
}
