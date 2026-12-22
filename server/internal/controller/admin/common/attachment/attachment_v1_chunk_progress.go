package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// ChunkProgress 查询分片上传状态
func (c *ControllerV1) ChunkProgress(ctx context.Context, req *v1.ChunkProgressReq) (res *v1.ChunkProgressRes, err error) {
	state, err := c.attachmentSvc.ChunkUploadStatus(ctx, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.ChunkProgressRes{ChunkState: chunkStateResponse(state)}, nil
}
