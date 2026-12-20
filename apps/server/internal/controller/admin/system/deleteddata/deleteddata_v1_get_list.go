package deleteddata

import (
	"context"

	"vogo/api/admin/system/deleteddata/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.deletedDataSvc.List(ctx, &model.DeletedDataListInput{
		Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keyword: req.Keyword, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{Id: item.Id, Values: item.Values, DeletedAt: item.DeletedAt, DeletedBy: item.DeletedBy, RestoreBlockedReason: item.RestoreBlockedReason, PurgeBlockedReason: item.PurgeBlockedReason})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, ViewMode: output.ViewMode}, nil
}
