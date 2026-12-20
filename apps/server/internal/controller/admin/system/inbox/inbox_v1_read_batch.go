package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

func (c *ControllerV1) ReadBatch(ctx context.Context, req *v1.ReadBatchReq) (*v1.ReadBatchRes, error) {
	return &v1.ReadBatchRes{}, c.noticeSvc.MarkInboxReadBatch(ctx, req.Ids)
}
