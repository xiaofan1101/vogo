package itemsynctarget

import (
	"context"

	"vogo/api/admin/configcenter/itemsynctarget/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.ItemSyncTargetList(ctx, req.SourceNamespaceId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ItemSyncTarget, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ItemSyncTarget{
			EnvironmentId: item.EnvironmentId, EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			ClusterId: item.ClusterId, ClusterCode: item.ClusterCode, ClusterName: item.ClusterName, DataCenter: item.DataCenter,
			NamespaceId: item.NamespaceId, NamespaceExists: item.NamespaceExists,
			Available: item.Available, UnavailableReason: item.UnavailableReason,
		})
	}
	return &v1.GetListRes{Items: items}, nil
}
