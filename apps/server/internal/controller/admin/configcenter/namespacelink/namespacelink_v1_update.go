package namespacelink

import (
	"context"

	"vogo/api/admin/configcenter/namespacelink/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.configCenterSvc.NamespaceLinkUpdate(ctx, model.ConfigCenterNamespaceLinkUpdateInput{Id: req.Id, ConfigCenterNamespaceLinkCreateInput: model.ConfigCenterNamespaceLinkCreateInput{TargetClusterId: req.TargetClusterId, SourceNamespaceId: req.SourceNamespaceId, NamespaceName: req.NamespaceName, Status: req.Status}})
	return &v1.UpdateRes{Id: id}, err
}
