// vogo:generated

package {{.ShortTable}}

import (
"context"
"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
 input := model.{{.EntityName}}CreateInput{ {{range .EditColumns}}
  {{.GoName}}: req.{{.GoName}},{{end}}
 }
 return &v1.CreateRes{}, c.svc.Create(ctx, input)
}
