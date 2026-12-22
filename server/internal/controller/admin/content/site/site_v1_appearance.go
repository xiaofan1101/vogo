package site

import (
	"context"

	"vogo/api/admin/content/site/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Appearance(ctx context.Context, req *v1.AppearanceReq) (res *v1.AppearanceRes, err error) {
	err = c.cmsSvc.SiteAppearanceSave(ctx, &model.CmsSiteAppearanceInput{Template: req.Template})
	return &v1.AppearanceRes{}, err
}
