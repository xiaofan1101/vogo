package member

import (
	v1 "vogo/api/api/member/v1"
	"vogo/internal/model"
)

func mapAuthOptions(out *model.MemberAuthOptions, err error) (*v1.AuthOptionsRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.AuthOptionsRes{
		SMS:             out.SMS,
		SMSRegistration: out.SMSRegistration,
		AllowedPrefixes: out.AllowedPrefixes,
	}
	if out.Providers != nil {
		res.Providers = make([]v1.AuthProvider, 0, len(out.Providers))
		for _, item := range out.Providers {
			res.Providers = append(res.Providers, v1.AuthProvider{
				ID:                item.ID,
				Provider:          item.Provider,
				Mode:              item.Mode,
				Scenes:            item.Scenes,
				AllowRegistration: item.AllowRegistration,
				MigrationUntil:    item.MigrationUntil,
			})
		}
	}
	return res, nil
}
func mapAuthStart(out *model.MemberAuthStartOutput, err error) (*v1.AuthStartRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.AuthStartRes{
		EntryURL:  out.EntryURL,
		FlowID:    out.FlowID,
		ExpiresIn: out.ExpiresIn,
	}
	return res, nil
}
func mapAuthResult(out *model.MemberAuthResult, err error) (*v1.AuthCompleteRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.AuthCompleteRes{
		Status:      out.Status,
		AccessToken: out.AccessToken,
		TenantID:    out.TenantID,
		MemberID:    out.MemberID,
		Username:    out.Username,
		Nickname:    out.Nickname,
		Grant:       out.Grant,
		FlowID:      out.FlowID,
		Restored:    out.Restored,
		MfaTicket:   out.MfaTicket,
	}
	return res, nil
}
func mapAuthSecurity(out *model.MemberSecurityInfo, err error) (*v1.AuthSecurityRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.AuthSecurityRes{
		HasLocalPassword: out.HasLocalPassword,
		PhoneID:          out.PhoneID,
		Phone:            out.Phone,
	}
	if out.Identities != nil {
		res.Identities = make([]v1.AuthIdentity, 0, len(out.Identities))
		for _, item := range out.Identities {
			res.Identities = append(res.Identities, v1.AuthIdentity{
				ID:         item.ID,
				Provider:   item.Provider,
				Name:       item.Name,
				Status:     item.Status,
				ProviderID: item.ProviderID,
				Available:  item.Available,
			})
		}
	}
	return res, nil
}
func mapSMSSend(out *model.MemberSMSSendOutput, err error) (*v1.SMSSendRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.SMSSendRes{
		ChallengeID:    out.ChallengeID,
		DeliveryStatus: out.DeliveryStatus,
		RetryAfter:     out.RetryAfter,
		ExpiresIn:      out.ExpiresIn,
	}
	return res, nil
}
func mapQR(out *model.MemberQROutput, err error) (*v1.QRRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.QRRes{
		ID:          out.ID,
		ScanURL:     out.ScanURL,
		DisplayCode: out.DisplayCode,
		Status:      out.Status,
		Origin:      out.Origin,
		DeviceHint:  out.DeviceHint,
		ExpiresIn:   out.ExpiresIn,
	}
	return res, nil
}
