package connection

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/agentmanager/connection/v1"
	"vogo/internal/consts"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	request := g.RequestFromCtx(ctx)
	if request == nil {
		return nil, missingTenantContextError()
	}
	tenantID := strings.TrimSpace(request.GetCtxVar(consts.CtxKeyTenantId).String())
	if tenantID == "" {
		return nil, missingTenantContextError()
	}
	snapshots, err := c.agentManagerSvc.ConnectionSnapshots(ctx, tenantID, req.NodeIds)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(snapshots))
	for _, snapshot := range snapshots {
		items = append(items, toAPIConnection(snapshot))
	}
	return &v1.GetListRes{Items: items}, nil
}
