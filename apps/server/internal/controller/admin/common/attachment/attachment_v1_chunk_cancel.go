package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// ChunkCancel 取消分片上传
func (c *ControllerV1) ChunkCancel(ctx context.Context, req *v1.ChunkCancelReq) (res *v1.ChunkCancelRes, err error) {
	if err := c.attachmentSvc.CancelChunkUpload(ctx, req.UploadId); err != nil {
		return nil, err
	}
	return &v1.ChunkCancelRes{}, nil
}
