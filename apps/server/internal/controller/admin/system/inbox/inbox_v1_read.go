package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

func (c *ControllerV1) Read(ctx context.Context, req *v1.ReadReq) (*v1.ReadRes, error) {
	return &v1.ReadRes{}, c.noticeSvc.MarkInboxRead(ctx, req.Id)
}
