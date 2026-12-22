package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

func (c *ControllerV1) ReadAll(ctx context.Context, req *v1.ReadAllReq) (*v1.ReadAllRes, error) {
	return &v1.ReadAllRes{}, c.noticeSvc.MarkAllInboxRead(ctx)
}
