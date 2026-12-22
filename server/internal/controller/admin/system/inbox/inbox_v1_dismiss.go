package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
)

func (c *ControllerV1) Dismiss(ctx context.Context, req *v1.DismissReq) (*v1.DismissRes, error) {
	return &v1.DismissRes{}, c.noticeSvc.DismissInboxItem(ctx, req.Ids)
}
