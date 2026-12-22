// vogo:generated

package {{.ShortTable}}

import (
"context"

"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &v1.DeleteRes{}, c.svc.Delete(ctx, req.Ids)
}
