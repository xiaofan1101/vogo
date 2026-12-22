// vogo:generated

package {{.ShortTable}}

import (
"context"

"vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}/v1"
commonController "vogo/internal/controller/admin/common"
"vogo/internal/model"
{{if .ItemTime}}"vogo/internal/library/genfield"{{end}}
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.svc.List(ctx, model.{{.EntityName}}ListInput{
		Page: req.Page,
		PageSize: req.PageSize,{{if .IsTree}}
		Pid: req.Pid, NodeId:req.NodeId, ExcludeId:req.ExcludeId,{{end}}{{range .QueryFields}}{{if .Range}}
		{{.FromGoName}}: req.{{.FromGoName}},
		{{.ToGoName}}: req.{{.ToGoName}},{{else}}
		{{.GoName}}: req.{{.GoName}},{{end}}{{end}}
		SortBy:req.SortBy,SortDirection:req.SortDirection,
 Filters: req.Filters,
		CreatedFrom: req.CreatedFrom,
		CreatedTo: req.CreatedTo,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id: item.Id,{{if .IsTree}}
			HasChildren:item.HasChildren, TreeParentName:item.TreeParentName, TreePath:item.TreePath,{{end}}{{range .ItemColumns}}
			{{.GoName}}: {{.OutputValue "item"}},{{if .IsAttachment}}
            {{.GoName}}Url: item.{{.GoName}}Url,
            {{.GoName}}Name: item.{{.GoName}}Name,{{end}}{{end}}
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
