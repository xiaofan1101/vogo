package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
)

func (c *cMember) MfaStatus(ctx context.Context, req *v1.MfaStatusReq) (*v1.MfaStatusRes, error) {
	ctx, a, err := memberBoundary(ctx, false, false, true)
	if err != nil {
		return nil, err
	}
	out, err := memberservice.MemberAuth().MfaStatus(ctx, a)
	if err != nil {
		return nil, err
	}
	return &v1.MfaStatusRes{Required: out.Required, Enabled: out.Enabled, RecoveryCodesLeft: out.RecoveryCodesLeft}, nil
}

func (c *cMember) MfaSetup(ctx context.Context, req *v1.MfaSetupReq) (*v1.MfaSetupRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	out, err := memberservice.MemberAuth().MfaSetup(ctx, a)
	if err != nil {
		return nil, err
	}
	return &v1.MfaSetupRes{OtpauthUri: out.OtpauthURI, Secret: out.Secret, Issuer: out.Issuer, Account: out.Account}, nil
}

func (c *cMember) MfaEnable(ctx context.Context, req *v1.MfaEnableReq) (*v1.MfaRecoveryCodesRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	codes, err := memberservice.MemberAuth().MfaEnable(ctx, a, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}

func (c *cMember) MfaDisable(ctx context.Context, req *v1.MfaDisableReq) (*v1.AuthEmptyRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	return &v1.AuthEmptyRes{}, memberservice.MemberAuth().MfaDisable(ctx, a, req.Code)
}

func (c *cMember) MfaRecoveryCodes(ctx context.Context, req *v1.MfaRecoveryCodesReq) (*v1.MfaRecoveryCodesRes, error) {
	ctx, a, err := memberBoundary(ctx, false, true, true)
	if err != nil {
		return nil, err
	}
	codes, err := memberservice.MemberAuth().MfaRegenerateRecoveryCodes(ctx, a, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.MfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}

func (c *cMember) MfaVerify(ctx context.Context, req *v1.MfaVerifyReq) (*v1.AuthCompleteRes, error) {
	if _, _, err := memberBoundary(ctx, false, true, false); err != nil {
		return nil, err
	}
	return mapAuthResult(memberservice.MemberAuth().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: req.Ticket, Code: req.Code}))
}
