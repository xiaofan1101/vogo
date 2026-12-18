package member

import (
	"context"

	v1 "vogo/api/admin/member"
	"vogo/internal/model"
	"vogo/internal/service/accountsecurity"
)

func (c *cMember) Security(ctx context.Context, req *v1.TenantMemberSecurityReq) (*v1.TenantMemberSecurityRes, error) {
	s, err := accountsecurity.Overview(ctx, true, req.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.TenantMemberSecurityRes{
		Active:            s.Active,
		Local:             s.Local,
		MfaEnabled:        s.MfaEnabled,
		MfaRequired:       s.MfaRequired,
		TenantMfaRequired: s.TenantMfaRequired,
		MfaSince:          s.MfaSince,
		RecoveryCount:     s.RecoveryCount,
		ChangeRequested:   s.ChangeRequested,
		MustChange:        s.MustChange,
		PasswordExpired:   s.PasswordExpired,
		PasswordChangedAt: s.PasswordChangedAt,
		LockedUntil:       s.LockedUntil,
		ValidFrom:         s.ValidFrom,
		ValidUntil:        s.ValidUntil,
		Mail:              s.Mail,
		MailVerified:      s.MailVerified,
		LoginPhone:        s.LoginPhone,
		PhoneVerified:     s.PhoneVerified,
		CanMail:           s.CanMail,
		CanSms:            s.CanSms,
		CanInvite:         s.CanInvite,
	}
	for _, d := range s.Devices {
		out.Devices = append(out.Devices, v1.TenantMemberSecurityDevice(d))
	}
	for _, b := range s.Bindings {
		out.Bindings = append(out.Bindings, v1.TenantMemberSecurityBinding(b))
	}
	for _, e := range s.Events {
		out.Events = append(out.Events, v1.TenantMemberSecurityEvent(e))
	}
	return out, nil
}

func (c *cMember) ManageSecurity(ctx context.Context, req *v1.TenantMemberManageSecurityReq) (*v1.TenantMemberManageSecurityRes, error) {
	err := accountsecurity.Apply(ctx, model.SecurityCommand{Member: true, IDs: req.Ids, Action: req.Action, OperatorCode: req.OperatorCode, Device: req.Device, From: req.From, Until: req.Until})
	return &v1.TenantMemberManageSecurityRes{}, err
}
