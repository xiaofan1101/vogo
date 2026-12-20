package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) MfaSetup(ctx context.Context, req *v1.MfaSetupReq) (*v1.MfaSetupRes, error) {
	ctx, a, err := c.memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	out, err := c.memberAuthSvc.MfaSetup(ctx, a)
	if err != nil {
		return nil, err
	}
	return &v1.MfaSetupRes{OtpauthUri: out.OtpauthURI, Secret: out.Secret, Issuer: out.Issuer, Account: out.Account}, nil
}
