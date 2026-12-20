package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Publish(ctx context.Context, req *v1.PublishReq) (*v1.PublishRes, error) {
	id, status, err := c.configCenterSvc.Publish(ctx, model.ConfigCenterPublishInput{
		NamespaceId: req.NamespaceId, ExpectedDraftVersion: req.ExpectedDraftVersion,
		Title: req.Title, Comment: req.Comment, ReleaseType: req.ReleaseType,
		GrayRule: model.ConfigCenterGrayRule{IPs: req.GrayRule.IPs, Labels: req.GrayRule.Labels},
	})
	return &v1.PublishRes{Id: id, Status: status}, err
}
