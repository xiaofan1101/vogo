// vogo:generated

package admin

import (
	"context"

	v1 "vogo/api/admin/{{.ModulePath}}"
	commonController "vogo/internal/controller/admin/common"
	{{if .HasGTime}}"vogo/internal/library/genfield"{{end}}
	"vogo/internal/middleware"
	"vogo/internal/model"
	service "vogo/internal/service/{{.ModulePath}}"{{if .HasExport}}
	"vogo/internal/service/system/exporttask"{{end}}
)

type cGenerated{{.EntityName}} struct{}

var generated{{.EntityName}} = cGenerated{{.EntityName}}{}

// init 登记这个生成模块：路由、各接口的权限码和回收站接口要认的权限码。路由前缀和权限规则的路径写成字面量，
// 接口契约（hack/contract）按这里的写法读出生成模块的接口。
//
// 生成后还要更新接口契约和字段权限目录（生成器不代跑，CI 会检查），在 apps/server 下依次运行：
//
//	go run ./hack/tools/gen-api-contract
//	python3 hack/tools/field-catalog/field_catalog.py
//
// 再在仓库根目录运行 pnpm exec oxfmt apps/server/internal/library/fieldpolicy/catalog.json，
// 然后重新编译启动后端。
// 字段权限目录要求表 {{.Table}} 写在 manifest/sql/shared.sql 里。详见 docs/vogo/development/backend.md 第 4 节。
func init() {
	RegisterGeneratedRoute("/{{.ModulePath}}/{{.ShortTable}}",
		generated{{.EntityName}}.List,
		generated{{.EntityName}}.Detail,
		generated{{.EntityName}}.Edit,
		generated{{.EntityName}}.Delete,{{if .HasStatus}}
		generated{{.EntityName}}.SetStatus,{{end}}
	)
	middleware.RegisterPermissionRule("GET", "/admin/{{.ModulePath}}/{{.ShortTable}}/list", []string{"{{.Resource}}:list"}, "", "")
	// 详情只给编辑弹窗作初值，含不进列表的字段，按编辑权限码放行。
	middleware.RegisterPermissionRule("GET", "/admin/{{.ModulePath}}/{{.ShortTable}}/detail", []string{"{{.Resource}}:edit"}, "", "")
	middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/edit", nil, "{{.Resource}}:add", "{{.Resource}}:edit")
	middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/delete", []string{"{{.Resource}}:delete"}, "", ""){{if .HasStatus}}
	// 改状态是编辑的一种，按编辑权限码放行。
	middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/status", []string{"{{.Resource}}:edit"}, "", ""){{end}}
	// 回收站资源由 service 在 init 里登记（service 先于本包初始化），这里让回收站接口认这个资源的 :deleted:list|restore|purge。
	middleware.RegisterDeletedDataResource("{{.Resource}}"){{if .HasExport}}
	exporttask.RegisterGeneratedList("{{.ExportTaskType}}", "{{.Resource}}", {{printf "%q" .DefaultOrder}},
		[]exporttask.GeneratedColumn{ {{range .ExportColumns}}{Name:"{{.Name}}",Code:"{{.TsName}}",Mode:"{{.FormMode}}"},{{end}} },
		"filters createdFrom createdTo selectedIds:ids{{range .QueryFields}}{{if .Range}} {{.FromParam}}:{{.BoundGoType}} {{.ToParam}}:{{.BoundGoType}}{{else}} {{.Param}}:{{.GoType}}{{end}}{{end}}",
		service.{{.EntityName}}().ListQuery){{end}}
}

func (c *cGenerated{{.EntityName}}) List(ctx context.Context, req *v1.{{.EntityName}}ListReq) (*v1.{{.EntityName}}ListRes, error) {
	output, err := service.{{.EntityName}}().List(ctx, model.{{.EntityName}}ListInput{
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
	items := make([]v1.{{.EntityName}}Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.{{.EntityName}}Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id: item.Id,{{if .IsTree}}
			HasChildren:item.HasChildren, TreeParentName:item.TreeParentName, TreePath:item.TreePath,{{end}}{{range .ItemColumns}}
			{{.GoName}}: {{.OutputValue "item"}},{{if .IsAttachment}}
            {{.GoName}}Url: item.{{.GoName}}Url,
            {{.GoName}}Name: item.{{.GoName}}Name,{{end}}{{end}}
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
		{{.GoName}}: {{.OutputValue "detail"}},{{if .IsAttachment}}
        {{.GoName}}{{.DetailURLSuffix}}: detail.{{.GoName}}{{.DetailURLSuffix}},{{end}}{{end}}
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
