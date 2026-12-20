// vogo:generated

package {{.ShortTable}}

import (
"context"
"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
 input := model.{{.EntityName}}CreateInput{ {{range .EditColumns}}
  {{.GoName}}: req.{{.GoName}},{{end}}
 }
 return &v1.UpdateRes{}, c.svc.Update(ctx, model.{{.EntityName}}UpdateInput{Id:req.Id, {{.EntityName}}CreateInput:input})
}
