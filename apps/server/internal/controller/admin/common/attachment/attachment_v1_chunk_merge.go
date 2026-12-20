package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// ChunkMerge 合并分片
func (c *ControllerV1) ChunkMerge(ctx context.Context, req *v1.ChunkMergeReq) (res *v1.ChunkMergeRes, err error) {
	state, err := c.attachmentSvc.CompleteChunkUpload(ctx, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.ChunkMergeRes{ChunkState: chunkStateResponse(state)}, nil
}
