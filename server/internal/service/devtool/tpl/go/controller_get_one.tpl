// vogo:generated

package {{.ShortTable}}

import (
"context"

"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
{{if .EditTime}}"vogo/internal/library/genfield"{{end}}
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	detail, err := c.svc.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{
		Id: detail.Id,{{range .EditColumns}}
		{{.GoName}}: {{.OutputValue "detail"}},{{if .IsAttachment}}
        {{.GoName}}{{.DetailURLSuffix}}: detail.{{.GoName}}{{.DetailURLSuffix}},{{end}}{{end}}
	}, nil
}
