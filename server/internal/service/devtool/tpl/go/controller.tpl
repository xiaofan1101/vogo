// vogo:generated

package {{.ShortTable}}

import (
"vogo/internal/middleware"{{if .HasExport}}
service "vogo/internal/service/{{.ModulePath}}"
"vogo/internal/service/system/exporttask"{{end}}
)

// 路由在 router/admin/generated.go 统一绑定。权限和导出任务由本包登记。
func init() {
middleware.RegisterPermissionRule("GET", "/admin/{{.ModulePath}}/{{.ShortTable}}/list", []string{"{{.Resource}}:list"})
	// 详情只给编辑弹窗作初值，含不进列表的字段，按编辑权限码放行。
	middleware.RegisterPermissionRule("GET", "/admin/{{.ModulePath}}/{{.ShortTable}}/detail", []string{"{{.Resource}}:edit"})
middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/create", []string{"{{.Resource}}:add"})
middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/update", []string{"{{.Resource}}:edit"})
	middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/delete", []string{"{{.Resource}}:delete"}){{if .HasStatus}}
	// 改状态是编辑的一种，按编辑权限码放行。
	middleware.RegisterPermissionRule("POST", "/admin/{{.ModulePath}}/{{.ShortTable}}/status", []string{"{{.Resource}}:edit"}){{end}}
	// 回收站资源由 service 在 init 里登记（service 先于本包初始化），这里让回收站接口认这个资源的 :deleted:list|restore|purge。
	middleware.RegisterDeletedDataResource("{{.Resource}}"){{if .HasExport}}
	exporttask.RegisterGeneratedList("{{.ExportTaskType}}", "{{.Resource}}", {{printf "%q" .DefaultOrder}},
		[]exporttask.GeneratedColumn{ {{range .ExportColumns}}{Name:"{{.Name}}",Code:"{{.TsName}}",Mode:"{{.FormMode}}"},{{end}} },
		"filters createdFrom createdTo selectedIds:ids{{range .QueryFields}}{{if .Range}} {{.FromParam}}:{{.BoundGoType}} {{.ToParam}}:{{.BoundGoType}}{{else}} {{.Param}}:{{.GoType}}{{end}}{{end}}",
		service.New{{.EntityName}}Service().ListQuery){{end}}
}
