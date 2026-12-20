// vogo:generated

package {{.ShortTable}}

import (
"context"

"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.svc.SetStatus(ctx, req.Ids, req.Status)
}
