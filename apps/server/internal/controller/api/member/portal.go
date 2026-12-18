package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
)

func (c *cMember) MemberRegister(ctx context.Context, req *v1.PortalMemberRegisterReq) (res *v1.PortalMemberRegisterRes, err error) {
	err = memberservice.Member().PortalRegister(ctx, mapPortalMemberRegisterInput(req, bizctx.Host(ctx)))
	return &v1.PortalMemberRegisterRes{}, err
}

func (c *cMember) MemberLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	output, err := memberservice.Member().PortalLogin(ctx, mapPortalMemberLoginInput(req, bizctx.Host(ctx)))
	if err != nil {
		return nil, err
	}
	return mapPortalMemberLoginOutput(output), nil
}

func (c *cMember) MemberProfile(ctx context.Context, req *v1.PortalMemberProfileReq) (*v1.PortalMemberProfileRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	if auth.MustChangePassword || auth.MfaSetupRequired {
		return &v1.PortalMemberProfileRes{TenantId: auth.TenantId, Id: auth.MemberId, Username: auth.Username, MustChangePassword: auth.MustChangePassword, MfaSetupRequired: auth.MfaSetupRequired}, nil
	}
	output, err := memberservice.Member().PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
	if err != nil {
		return nil, err
	}
	return mapPortalMemberProfileOutput(output), nil
}
