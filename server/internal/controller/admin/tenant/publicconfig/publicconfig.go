package publicconfig

import (
	publicconfigv1 "vogo/api/admin/tenant/publicconfig/v1"
	"vogo/internal/model"
)

func tenantPublicConfigInput(req *publicconfigv1.ConfigReq) *model.TenantPublicConfigInput {
	return &model.TenantPublicConfigInput{TenantId: req.TenantId, Host: req.Host}
}

func tenantPublicConfigResponse(output *model.TenantPublicConfigOutput) *publicconfigv1.ConfigRes {
	return &publicconfigv1.ConfigRes{
		TenantId: output.TenantId, Name: output.Name, SystemName: output.SystemName,
		Domain: output.Domain, Logo: output.Logo, LogoDark: output.LogoDark, Favicon: output.Favicon,
		PrimaryColor: output.PrimaryColor, DefaultAppearance: output.DefaultAppearance,
		LoginSlogan: output.LoginSlogan, LoginImage: output.LoginImage,
		CopyrightOwner: output.CopyrightOwner, ICP: output.ICP,
		AdminEntryEnabled: output.AdminEntryEnabled, DefaultHomePath: output.DefaultHomePath,
		RememberAccountEnabled: output.RememberAccountEnabled,
		LoginCaptchaRequired:   output.LoginCaptchaRequired,
	}
}
