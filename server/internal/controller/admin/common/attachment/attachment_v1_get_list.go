package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

// GetList 获取附件列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "attachment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.attachmentSvc.List(ctx, &model.AttachmentListInput{
		Page:     req.Page,
		PageSize: req.PageSize,
		Name:     req.Name,
		Ext:      req.Ext,
		Driver:   req.Driver,

		Uploader:    req.Uploader,
		CreatedFrom: req.CreatedFrom,
		CreatedTo:   req.CreatedTo,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{
			Id:        item.Id,
			Name:      item.Name,
			Size:      item.Size,
			Ext:       item.Ext,
			MimeType:  item.MimeType,
			Driver:    item.Driver,
			Status:    item.Status,
			CreatedBy: item.CreatedBy,
			CreatedAt: viewtime.Format(item.CreatedAt),

			CreatedByName:     item.CreatedByName,
			ThumbnailUrl:      item.ThumbnailUrl,
			StorageConfigName: item.StorageConfigName,
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
