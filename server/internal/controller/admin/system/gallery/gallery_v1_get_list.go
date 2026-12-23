package gallery

import (
	"context"

	"vogo/api/admin/system/gallery/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

// GetList 获取图库图片列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.gallerySvc.List(ctx, &model.GalleryListInput{
		Source: req.Source, Name: req.Name, Status: req.Status, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Status: item.Status,
			Sort: item.Sort, Source: item.Source, Editable: item.Editable, Url: item.Url, ExpiresAt: item.ExpiresAt,
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
