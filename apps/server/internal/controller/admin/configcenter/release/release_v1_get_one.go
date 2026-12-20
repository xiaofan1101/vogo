package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	data, err := c.configCenterSvc.ReleaseDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	diff := make([]v1.DiffItem, 0, len(data.Diff))
	for _, item := range data.Diff {
		diff = append(diff, v1.DiffItem{Key: item.Key, OldValue: item.OldValue, NewValue: item.NewValue, ValueType: item.ValueType, IsSecret: item.IsSecret, Change: item.Change})
	}
	return &v1.GetOneRes{Release: toReleaseItems([]model.ConfigCenterReleaseItem{data.Release})[0], Diff: diff}, nil
}
