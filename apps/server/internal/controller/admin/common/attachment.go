package common

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/utility/viewtime"
)

var Attachment = cAttachment{}

type cAttachment struct{}

// Usage 获取附件用量、存储配额与上传限制
func (c *cAttachment) Usage(ctx context.Context, req *v1.AttachmentUsageReq) (res *v1.AttachmentUsageRes, err error) {
	output, err := systemattachment.Attachment().Usage(ctx)
	if err != nil {
		return nil, err
	}
	allowedExt := output.AllowedExt
	if allowedExt == nil {
		allowedExt = []string{}
	}
	return &v1.AttachmentUsageRes{
		FileCount: output.FileCount, TotalSize: output.TotalSize, QuotaMb: output.QuotaMb,
		MaxSizeMb: output.MaxSizeMb, AllowedExt: allowedExt,
	}, nil
}

// List 获取附件列表
func (c *cAttachment) List(ctx context.Context, req *v1.AttachmentListReq) (res *v1.AttachmentListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "attachment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := systemattachment.Attachment().List(ctx, &model.AttachmentListInput{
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
			CreatedAt: viewtime.Format(item.CreatedAt),

			CreatedByName:     item.CreatedByName,
			ThumbnailUrl:      item.ThumbnailUrl,
			StorageConfigName: item.StorageConfigName,
		})
	}
	return &v1.AttachmentListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

// SignUrl 获取附件临时访问地址
func (c *cAttachment) SignUrl(ctx context.Context, req *v1.AttachmentSignUrlReq) (res *v1.AttachmentSignUrlRes, err error) {
	output, err := systemattachment.Attachment().SignUrl(ctx, req.Id, req.Disposition)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentSignUrlRes{Url: output.URL, ExpiresAt: output.ExpiresAt}, nil
}

// References 查看附件被哪些业务记录引用
func (c *cAttachment) References(ctx context.Context, req *v1.AttachmentReferencesReq) (res *v1.AttachmentReferencesRes, err error) {
	references, err := systemattachment.Attachment().References(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.AttachmentReference, 0, len(references))
	for _, reference := range references {
		ids := make([]string, 0, len(reference.RecordIds))
		for _, id := range reference.RecordIds {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.AttachmentReference{Table: reference.Table, Column: reference.Column, Count: reference.Count, RecordIds: ids})
	}
	return &v1.AttachmentReferencesRes{Items: items}, nil
}

// Delete 删除附件
func (c *cAttachment) Delete(ctx context.Context, req *v1.AttachmentDeleteReq) (res *v1.AttachmentDeleteRes, err error) {
	err = systemattachment.Attachment().Delete(ctx, req.Ids)
	return &v1.AttachmentDeleteRes{}, err
}

// Rename 重命名附件
func (c *cAttachment) Rename(ctx context.Context, req *v1.AttachmentRenameReq) (res *v1.AttachmentRenameRes, err error) {
	err = systemattachment.Attachment().Rename(ctx, req.Id, req.Name)
	return &v1.AttachmentRenameRes{}, err
}

// DownloadArchive 把选中的附件打包成 zip 下载
func (c *cAttachment) DownloadArchive(ctx context.Context, req *v1.AttachmentDownloadReq) (res *v1.AttachmentDownloadRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	return nil, systemattachment.Attachment().DownloadArchive(ctx, req.Ids, func(size int64, deadline time.Time) (io.Writer, error) {
		// 慢速读取的客户端到截止时间后写入失败，服务端随即结束下载、释放打包名额。
		if err := setResponseWriteDeadline(r, deadline); err != nil {
			return nil, err
		}
		fileName := "files-" + time.Now().Format("20060102-150405") + ".zip"
		r.Response.Header().Set("Content-Type", "application/zip")
		r.Response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		r.Response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
		r.Response.Header().Set("Cache-Control", "no-store")
		r.Response.Header().Set("X-Content-Type-Options", "nosniff")
		return r.Response.RawWriter(), nil
	})
}

// setResponseWriteDeadline 给本次响应的底层连接设置写出截止时间。GoFrame 的响应包装没有 Unwrap，
// 要用 net/http 原始的 ResponseWriter 才能设置；连接不支持时返回错误，调用方不写出任何内容。
func setResponseWriteDeadline(r *ghttp.Request, deadline time.Time) error {
	return http.NewResponseController(r.Response.Writer.ResponseWriter).SetWriteDeadline(deadline)
}

// Upload 上传附件
func (c *cAttachment) Upload(ctx context.Context, req *v1.AttachmentUploadReq) (res *v1.AttachmentUploadRes, err error) {
	input := &model.AttachmentUploadInput{}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	id, err := systemattachment.Attachment().Upload(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentUploadRes{Id: id}, nil
}

// ChunkBegin 开始或继续分片上传
func (c *cAttachment) ChunkBegin(ctx context.Context, req *v1.AttachmentChunkBeginReq) (res *v1.AttachmentChunkBeginRes, err error) {
	state, err := systemattachment.Attachment().StartChunkUpload(ctx, model.AttachmentChunkStartInput{
		Name: req.Name, Size: req.Size, LastModified: req.LastModified, HeadSHA256: req.HeadSha256,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentChunkBeginRes{AttachmentChunkState: chunkStateResponse(state)}, nil
}

// ChunkUpload 上传分片
func (c *cAttachment) ChunkUpload(ctx context.Context, req *v1.AttachmentChunkUploadReq) (res *v1.AttachmentChunkUploadRes, err error) {
	input := model.AttachmentChunkInput{UploadID: req.UploadId, Index: req.Index}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	if err := systemattachment.Attachment().UploadChunk(ctx, input); err != nil {
		return nil, err
	}
	return &v1.AttachmentChunkUploadRes{}, nil
}

// ChunkMerge 合并分片
func (c *cAttachment) ChunkMerge(ctx context.Context, req *v1.AttachmentChunkMergeReq) (res *v1.AttachmentChunkMergeRes, err error) {
	state, err := systemattachment.Attachment().CompleteChunkUpload(ctx, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentChunkMergeRes{AttachmentChunkState: chunkStateResponse(state)}, nil
}

// ChunkProgress 查询分片上传状态
func (c *cAttachment) ChunkProgress(ctx context.Context, req *v1.AttachmentChunkProgressReq) (res *v1.AttachmentChunkProgressRes, err error) {
	state, err := systemattachment.Attachment().ChunkUploadStatus(ctx, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentChunkProgressRes{AttachmentChunkState: chunkStateResponse(state)}, nil
}

// ChunkCancel 取消分片上传
func (c *cAttachment) ChunkCancel(ctx context.Context, req *v1.AttachmentChunkCancelReq) (res *v1.AttachmentChunkCancelRes, err error) {
	if err := systemattachment.Attachment().CancelChunkUpload(ctx, req.UploadId); err != nil {
		return nil, err
	}
	return &v1.AttachmentChunkCancelRes{}, nil
}

func chunkStateResponse(state *model.AttachmentChunkState) v1.AttachmentChunkState {
	return v1.AttachmentChunkState{
		UploadId: state.UploadID, ChunkSize: state.ChunkSize, ChunkCount: state.ChunkCount, ReceivedChunks: state.ReceivedChunks,
		Status: state.Status, AttachmentId: state.AttachmentID, Error: state.Error,
	}
}
