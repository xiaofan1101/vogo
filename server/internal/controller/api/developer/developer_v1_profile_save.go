package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) ProfileSave(ctx context.Context, req *v1.ProfileSaveReq) (*v1.ProfileSaveRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ProfileSaveRes{}, c.openAPISvc.SaveDeveloperProfile(ctx, caller, model.OpenAPIDeveloperProfileInput{
		DisplayName: req.DisplayName, ContactName: req.ContactName, Website: req.Website, Agreed: req.Agreed, AgreementVersion: req.AgreementVersion,
	})
}
