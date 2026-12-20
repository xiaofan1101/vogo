package content

import (
	"context"

	"vogo/api/api/content/v1"
)

func (c *ControllerV1) PortalLegalVersions(ctx context.Context, req *v1.PortalLegalVersionsReq) (res *v1.PortalLegalVersionsRes, err error) {
	output, err := c.cmsSvc.PortalLegalVersions(ctx, mapTenantPublicConfigInput(req.TenantId, req.Host))
	if err != nil {
		return nil, err
	}
	return &v1.PortalLegalVersionsRes{TermsVersion: output.TermsVersion, PrivacyVersion: output.PrivacyVersion}, nil
}
