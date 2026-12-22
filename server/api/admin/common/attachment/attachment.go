// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

type IAttachmentV1 interface {
	ChunkBegin(ctx context.Context, req *v1.ChunkBeginReq) (res *v1.ChunkBeginRes, err error)
	ChunkCancel(ctx context.Context, req *v1.ChunkCancelReq) (res *v1.ChunkCancelRes, err error)
	ChunkMerge(ctx context.Context, req *v1.ChunkMergeReq) (res *v1.ChunkMergeRes, err error)
	ChunkProgress(ctx context.Context, req *v1.ChunkProgressReq) (res *v1.ChunkProgressRes, err error)
	ChunkUpload(ctx context.Context, req *v1.ChunkUploadReq) (res *v1.ChunkUploadRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	References(ctx context.Context, req *v1.ReferencesReq) (res *v1.ReferencesRes, err error)
	Rename(ctx context.Context, req *v1.RenameReq) (res *v1.RenameRes, err error)
	SignUrl(ctx context.Context, req *v1.SignUrlReq) (res *v1.SignUrlRes, err error)
	Upload(ctx context.Context, req *v1.UploadReq) (res *v1.UploadRes, err error)
	Usage(ctx context.Context, req *v1.UsageReq) (res *v1.UsageRes, err error)
}
