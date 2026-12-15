package system

import (
	"context"
	"vogo/internal/library/pgmodel"

	v1 "vogo/api/admin/system"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	systemgallery "vogo/internal/service/system/gallery"
)

var Gallery = cGallery{}

type cGallery struct{}

// List 获取图库图片列表
func (c *cGallery) List(ctx context.Context, req *v1.GalleryListReq) (res *v1.GalleryListRes, err error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := systemgallery.Gallery().List(ctx, &model.GalleryListInput{
		Source: req.Source, Name: req.Name, Status: req.Status, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.GalleryItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.GalleryItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Status: item.Status,
			Sort: item.Sort, Source: item.Source, Editable: item.Editable, Url: item.Url, ExpiresAt: item.ExpiresAt,
		})
	}
	return &v1.GalleryListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

// Create 上传图库图片
func (c *cGallery) Create(ctx context.Context, req *v1.GalleryCreateReq) (res *v1.GalleryCreateRes, err error) {
	input := &model.GalleryCreateInput{Name: req.Name, Sort: req.Sort, Status: req.Status}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	id, err := systemgallery.Gallery().Create(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.GalleryCreateRes{Id: id}, nil
}

// Update 修改图库图片
func (c *cGallery) Update(ctx context.Context, req *v1.GalleryUpdateReq) (res *v1.GalleryUpdateRes, err error) {
	err = systemgallery.Gallery().Update(ctx, &model.GalleryUpdateInput{Id: req.Id, Name: req.Name, Sort: req.Sort, Status: req.Status})
	return &v1.GalleryUpdateRes{}, err
}

// Delete 删除图库图片
func (c *cGallery) Delete(ctx context.Context, req *v1.GalleryDeleteReq) (res *v1.GalleryDeleteRes, err error) {
	err = systemgallery.Gallery().Delete(ctx, req.Ids)
	return &v1.GalleryDeleteRes{}, err
}
