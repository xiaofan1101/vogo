package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

func (c *ControllerV1) Clear(ctx context.Context, req *v1.ClearReq) (*v1.ClearRes, error) {
	return &v1.ClearRes{}, c.noticeSvc.ClearInbox(ctx)
}
