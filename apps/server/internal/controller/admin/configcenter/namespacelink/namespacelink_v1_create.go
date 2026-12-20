package namespacelink

import (
	"context"

	"vogo/api/admin/configcenter/namespacelink/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.configCenterSvc.NamespaceLinkCreate(ctx, model.ConfigCenterNamespaceLinkCreateInput{
		TargetClusterId: req.TargetClusterId, SourceNamespaceId: req.SourceNamespaceId,
		NamespaceName: req.NamespaceName, Status: req.Status,
	})
	return &v1.CreateRes{Id: id}, err
}
