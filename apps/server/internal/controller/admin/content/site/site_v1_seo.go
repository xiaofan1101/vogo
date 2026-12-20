package site

import (
	"context"

	"vogo/api/admin/content/site/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Seo(ctx context.Context, req *v1.SeoReq) (res *v1.SeoRes, err error) {
	err = c.cmsSvc.SiteSeoSave(ctx, &model.CmsSiteSeoInput{SeoTitle: req.SeoTitle, SeoKeywords: req.SeoKeywords, SeoDescription: req.SeoDescription})
	return &v1.SeoRes{}, err
}
