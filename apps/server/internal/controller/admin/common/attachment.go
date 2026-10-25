package common

import (
	"context"

	v1 "vogo/api/admin/common"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

var Attachment = cAttachment{}

type cAttachment struct{}

// List 获取附件列表
func (c *cAttachment) Usage(ctx context.Context, req *v1.AttachmentUsageReq) (res *v1.AttachmentUsageRes, err error) {
	output, err := systemservice.Attachment().Usage(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentUsageRes{FileCount: output.FileCount, TotalSize: output.TotalSize, QuotaMb: output.QuotaMb}, nil
}

func (c *cAttachment) List(ctx context.Context, req *v1.AttachmentListReq) (res *v1.AttachmentListRes, err error) {
	output, err := systemservice.Attachment().List(ctx, &model.AttachmentListInput{
		Page:     req.Page,
		PageSize: req.PageSize,
		Name:     req.Name,
		Ext:      req.Ext,
		Driver:   req.Driver,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AttachmentItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.AttachmentItem{
			Id:        item.Id,
			Name:      item.Name,
			Size:      item.Size,
			Ext:       item.Ext,
			MimeType:  item.MimeType,
			Driver:    item.Driver,
			Status:    item.Status,
			CreatedBy: item.CreatedBy,
			CreatedAt: item.CreatedAt,
		})
	}
	return &v1.AttachmentListRes{Items: items, Total: output.Total}, nil
}

// SignUrl 获取附件临时访问地址
func (c *cAttachment) SignUrl(ctx context.Context, req *v1.AttachmentSignUrlReq) (res *v1.AttachmentSignUrlRes, err error) {
	output, err := systemservice.Attachment().SignUrl(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentSignUrlRes{Url: output.URL, ExpiresAt: output.ExpiresAt}, nil
}

// Delete 删除附件
func (c *cAttachment) Delete(ctx context.Context, req *v1.AttachmentDeleteReq) (res *v1.AttachmentDeleteRes, err error) {
	err = systemservice.Attachment().Delete(ctx, req.Ids)
	return &v1.AttachmentDeleteRes{}, err
}

// Upload 上传附件
func (c *cAttachment) Upload(ctx context.Context, req *v1.AttachmentUploadReq) (res *v1.AttachmentUploadRes, err error) {
	input := &model.AttachmentUploadInput{}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	id, err := systemservice.Attachment().Upload(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentUploadRes{Id: id}, nil
}
