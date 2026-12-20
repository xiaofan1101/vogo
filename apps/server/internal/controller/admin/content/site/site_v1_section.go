package site

import (
	"context"

	"vogo/api/admin/content/site/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Section(ctx context.Context, req *v1.SectionReq) (res *v1.SectionRes, err error) {
	err = c.cmsSvc.SiteSectionSave(ctx, &model.CmsSiteSectionInput{
		Code: req.Code, Title: req.Title, Subtitle: req.Subtitle, Content: req.Content,
		Image: req.Image, LinkUrl: req.LinkUrl, Extra: req.Extra, Status: req.Status,
	})
	return &v1.SectionRes{}, err
}
