package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
	"vogo/internal/model"
)

// ChunkUpload 上传分片
func (c *ControllerV1) ChunkUpload(ctx context.Context, req *v1.ChunkUploadReq) (res *v1.ChunkUploadRes, err error) {
	input := model.AttachmentChunkInput{UploadID: req.UploadId, Index: req.Index}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	if err := c.attachmentSvc.UploadChunk(ctx, input); err != nil {
		return nil, err
	}
	return &v1.ChunkUploadRes{}, nil
}
