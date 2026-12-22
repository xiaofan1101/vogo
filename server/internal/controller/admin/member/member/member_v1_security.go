package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
	"vogo/internal/service/accountsecurity"
)

func (c *ControllerV1) Security(ctx context.Context, req *v1.SecurityReq) (*v1.SecurityRes, error) {
	s, err := accountsecurity.Overview(ctx, true, req.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.SecurityRes{
		Active:            s.Active,
		Username:          s.Username,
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
		out.Devices = append(out.Devices, v1.SecurityDevice(d))
	}
	for _, b := range s.Bindings {
		out.Bindings = append(out.Bindings, v1.SecurityBinding(b))
	}
	for _, e := range s.Events {
		out.Events = append(out.Events, v1.SecurityEvent(e))
	}
	return out, nil
}
