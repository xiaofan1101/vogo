package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/model"
	"vogo/internal/service/accountsecurity"
)

func (c *cUser) Security(ctx context.Context, req *v1.UserSecurityReq) (*v1.UserSecurityRes, error) {
	s, err := accountsecurity.Overview(ctx, false, req.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.UserSecurityRes{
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
		out.Devices = append(out.Devices, v1.UserSecurityDevice(d))
	}
	for _, b := range s.Bindings {
		out.Bindings = append(out.Bindings, v1.UserSecurityBinding(b))
	}
	for _, e := range s.Events {
		out.Events = append(out.Events, v1.UserSecurityEvent(e))
	}
	return out, nil
}

func (c *cUser) ManageSecurity(ctx context.Context, req *v1.UserManageSecurityReq) (*v1.UserManageSecurityRes, error) {
	err := accountsecurity.Apply(ctx, model.SecurityCommand{Member: false, IDs: req.Ids, Action: req.Action, OperatorCode: req.OperatorCode, Device: req.Device, From: req.From, Until: req.Until})
	return &v1.UserManageSecurityRes{}, err
}

func (c *cUser) VerifyContact(ctx context.Context, req *v1.UserVerifyContactReq) (*v1.UserVerifyContactRes, error) {
	return &v1.UserVerifyContactRes{}, accountsecurity.ConfirmContact(ctx, req.Channel, req.Code, req.Password)
}
