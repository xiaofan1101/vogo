package {{.ModulePath}}

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/{{.ModulePath}}"
	"vogo/internal/consts"
	"vogo/utility"
)

type s{{.EntityName}} struct{}

var {{.VarName}}Service = &s{{.EntityName}}{}

func {{.EntityName}}() *s{{.EntityName}} {
	return {{.VarName}}Service
}

// List {{.Comment}}列表
func (s *s{{.EntityName}}) List(ctx context.Context, req *v1.{{.EntityName}}ListReq) (res *v1.{{.EntityName}}ListRes, err error) {
	res = &v1.{{.EntityName}}ListRes{}
	query := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}")
	query = query.Where("deleted_at IS NULL")
{{range .QueryColumns}}{{if eq .QueryWhere "="}}	if req.{{.GoName}} != {{if eq .GoType "string"}}""{{else if eq .GoType "int64"}}0{{else if eq .GoType "int"}}0{{else if eq .GoType "float64"}}0{{else}}nil{{end}} {
		query = query.Where("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere "LIKE %...%"}}	if req.{{.GoName}} != "" {
		query = query.WhereLike("{{.Name}}", "%"+req.{{.GoName}}+"%")
	}
{{else if eq .QueryWhere "LIKE"}}	if req.{{.GoName}} != "" {
		query = query.WhereLike("{{.Name}}", req.{{.GoName}}+"%")
	}
{{else if eq .QueryWhere "BETWEEN"}}	// {{.Dc}} 范围查询由前端传入起止时间参数处理
{{else if eq .QueryWhere "!="}}	if req.{{.GoName}} != {{if eq .GoType "string"}}""{{else}}0{{end}} {
		query = query.WhereNot("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere ">"}}	if req.{{.GoName}} != 0 {
		query = query.WhereGT("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere ">="}}	if req.{{.GoName}} != 0 {
		query = query.WhereGTE("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere "<"}}	if req.{{.GoName}} != 0 {
		query = query.WhereLT("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere "<="}}	if req.{{.GoName}} != 0 {
		query = query.WhereLTE("{{.Name}}", req.{{.GoName}})
	}
{{else if eq .QueryWhere "IN"}}	// {{.Dc}} IN 查询
{{else if eq .QueryWhere "NOT IN"}}	// {{.Dc}} NOT IN 查询
{{else}}	if req.{{.GoName}} != {{if eq .GoType "string"}}""{{else}}0{{end}} {
		query = query.Where("{{.Name}}", req.{{.GoName}})
	}
{{end}}{{end}}	res.Total, err = query.Count()
	if err != nil {
		return nil, err
	}
{{if .SortColumns}}	query = query{{range .SortColumns}}.OrderAsc("{{.Name}}"){{end}}
{{else}}	query = query.OrderDesc("id")
{{end}}	err = query.Page(req.Page, req.PageSize).Scan(&res.Items)
	return
}

// Edit {{.Comment}}新增/编辑
func (s *s{{.EntityName}}) Edit(ctx context.Context, req *v1.{{.EntityName}}EditReq) error {
	data := g.Map{ {{range .EditColumns}}
		"{{.Name}}": req.{{.GoName}},{{end}}
	}
	if req.Id > 0 {
		data["updated_by"] = g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64()
		_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").Where("id", req.Id).Data(data).Update()
		return err
	}
	data["id"] = utility.GenID()
	data["tenant_id"] = g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	data["created_by"] = g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64()
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").Data(data).Insert()
	return err
}

// Delete {{.Comment}}删除
func (s *s{{.EntityName}}) Delete(ctx context.Context, ids []int64) error {
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").
		WhereIn("id", ids).
		Data(g.Map{
			"deleted_at": gtime.Now(),
			"deleted_by": g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64(),
		}).Update()
	return err
}
{{if .HasStatus}}
// SetStatus {{.Comment}}状态变更
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").Where("id", id).Data(g.Map{"status": status}).Update()
	return err
}
{{end}}
