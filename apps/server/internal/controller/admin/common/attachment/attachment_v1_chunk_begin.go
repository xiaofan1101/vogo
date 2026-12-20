package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
	"vogo/internal/model"
)

// ChunkBegin 开始或继续分片上传
func (c *ControllerV1) ChunkBegin(ctx context.Context, req *v1.ChunkBeginReq) (res *v1.ChunkBeginRes, err error) {
	state, err := c.attachmentSvc.StartChunkUpload(ctx, model.AttachmentChunkStartInput{
		Name: req.Name, Size: req.Size, LastModified: req.LastModified, HeadSHA256: req.HeadSha256,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ChunkBeginRes{ChunkState: chunkStateResponse(state)}, nil
}
