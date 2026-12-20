package namespace

import (
	"context"

	"vogo/api/admin/configcenter/namespace/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.NamespaceList(ctx, req.ClusterId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data))
	for _, item := range data {
		items = append(items, v1.Item{
			Id: item.Id, AppId: item.AppId, ClusterId: item.ClusterId, Name: item.Name, Format: item.Format,
			IsPublic: item.IsPublic, CurrentReleaseId: item.CurrentReleaseId, CurrentGrayReleaseId: item.CurrentGrayReleaseId,
			DraftVersion: item.DraftVersion, PublishedVersion: item.PublishedVersion, Status: item.Status,
			HasDraftChanges: item.HasDraftChanges,
			Remark:          item.Remark, UpdatedAt: viewtime.Format(item.UpdatedAt),
		})
	}
	return &v1.GetListRes{Items: items}, nil
}
