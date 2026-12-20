package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) PortalMemberProfile(ctx context.Context, req *v1.PortalMemberProfileReq) (*v1.PortalMemberProfileRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	if auth.MustChangePassword || auth.MfaSetupRequired {
		return &v1.PortalMemberProfileRes{TenantId: auth.TenantId, Id: auth.MemberId, Username: auth.Username, MustChangePassword: auth.MustChangePassword, MfaSetupRequired: auth.MfaSetupRequired}, nil
	}
	output, err := c.memberSvc.PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
	if err != nil {
		return nil, err
	}
	return mapPortalMemberProfileOutput(output), nil
}
