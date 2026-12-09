// vogo:generated

package admin

import (
	"context"

	v1 "vogo/api/admin/{{.ModulePath}}"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/middleware"
	"vogo/internal/model"
	service "vogo/internal/service/{{.ModulePath}}"
)

type cGenerated{{.EntityName}} struct{}

var generated{{.EntityName}} = cGenerated{{.EntityName}}{}

func init() {
	RegisterGeneratedRoute("/{{.ModulePath}}/{{.ShortTable}}",
		generated{{.EntityName}}.List,
		generated{{.EntityName}}.Detail,
		generated{{.EntityName}}.Edit,
		generated{{.EntityName}}.Delete,{{if .HasStatus}}
		generated{{.EntityName}}.SetStatus,{{end}}
	)
	basePath := "/admin/{{.ModulePath}}/{{.ShortTable}}"
	middleware.RegisterPermissionRule("GET", basePath+"/list", []string{"{{.ModulePath}}:{{.ShortTable}}:list"}, "", "")
	// 详情只给编辑弹窗作初值，含不进列表的字段，按编辑权限码放行。
	middleware.RegisterPermissionRule("GET", basePath+"/detail", []string{"{{.ModulePath}}:{{.ShortTable}}:edit"}, "", "")
	middleware.RegisterPermissionRule("POST", basePath+"/edit", nil, "{{.ModulePath}}:{{.ShortTable}}:add", "{{.ModulePath}}:{{.ShortTable}}:edit")
	middleware.RegisterPermissionRule("POST", basePath+"/delete", []string{"{{.ModulePath}}:{{.ShortTable}}:delete"}, "", ""){{if .HasStatus}}
	// 改状态是编辑的一种，按编辑权限码放行。
	middleware.RegisterPermissionRule("POST", basePath+"/status", []string{"{{.ModulePath}}:{{.ShortTable}}:edit"}, "", ""){{end}}
}

func (c *cGenerated{{.EntityName}}) List(ctx context.Context, req *v1.{{.EntityName}}ListReq) (*v1.{{.EntityName}}ListRes, error) {
	output, err := service.{{.EntityName}}().List(ctx, model.{{.EntityName}}ListInput{
		Page: req.Page,
		PageSize: req.PageSize,{{range .QueryColumns}}
		{{.GoName}}: req.{{.GoName}},{{end}}
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.{{.EntityName}}Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.{{.EntityName}}Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id: item.Id,{{range .ItemColumns}}
			{{.GoName}}: item.{{.GoName}},{{end}}
		})
	}
	return &v1.{{.EntityName}}ListRes{Items: items, Total: output.Total}, nil
}

func (c *cGenerated{{.EntityName}}) Detail(ctx context.Context, req *v1.{{.EntityName}}DetailReq) (*v1.{{.EntityName}}DetailRes, error) {
	detail, err := service.{{.EntityName}}().Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.{{.EntityName}}DetailRes{
		Id: detail.Id,{{range .EditColumns}}
		{{.GoName}}: detail.{{.GoName}},{{end}}
	}, nil
}

func (c *cGenerated{{.EntityName}}) Edit(ctx context.Context, req *v1.{{.EntityName}}EditReq) (*v1.{{.EntityName}}EditRes, error) {
	err := service.{{.EntityName}}().Edit(ctx, model.{{.EntityName}}EditInput{
		Id: req.Id,{{range .EditColumns}}
		{{.GoName}}: req.{{.GoName}},{{end}}
	})
	return &v1.{{.EntityName}}EditRes{}, err
}

func (c *cGenerated{{.EntityName}}) Delete(ctx context.Context, req *v1.{{.EntityName}}DeleteReq) (*v1.{{.EntityName}}DeleteRes, error) {
	return &v1.{{.EntityName}}DeleteRes{}, service.{{.EntityName}}().Delete(ctx, req.Ids)
}
{{if .HasStatus}}
func (c *cGenerated{{.EntityName}}) SetStatus(ctx context.Context, req *v1.{{.EntityName}}StatusReq) (*v1.{{.EntityName}}StatusRes, error) {
	return &v1.{{.EntityName}}StatusRes{}, service.{{.EntityName}}().SetStatus(ctx, req.Ids, req.Status)
}
{{end}}
