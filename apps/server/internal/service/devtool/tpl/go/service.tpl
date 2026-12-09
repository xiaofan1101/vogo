// vogo:generated

package {{.ModulePath}}

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type s{{.EntityName}} struct{}

var {{.VarName}}Service = &s{{.EntityName}}{}

func {{.EntityName}}() *s{{.EntityName}} {
	return {{.VarName}}Service
}

func (s *s{{.EntityName}}) List(ctx context.Context, input model.{{.EntityName}}ListInput) (*model.{{.EntityName}}ListOutput, error) {
	buildQuery := func() *gdb.Model {
		query := dao.{{.EntityName}}.Ctx(ctx).Where(do.{{.EntityName}}{TenantId: bizctx.TenantIDOrDefault(ctx)})
{{range .QueryColumns}}{{if eq .QueryWhere "LIKE %...%"}}		if input.{{.GoName}} != "" {
			query = query.Where("{{.Name}} ILIKE ?", "%"+input.{{.GoName}}+"%")
		}
{{else if eq .QueryWhere "LIKE"}}		if input.{{.GoName}} != "" {
			query = query.Where("{{.Name}} ILIKE ?", input.{{.GoName}}+"%")
		}
{{else if eq .QueryWhere "!="}}		if input.{{.GoName}} != {{if eq .GoType "string"}}""{{else}}0{{end}} {
			query = query.Where("{{.Name}} != ?", input.{{.GoName}})
		}
{{else if eq .QueryWhere ">"}}		if input.{{.GoName}} != 0 {
			query = query.Where("{{.Name}} > ?", input.{{.GoName}})
		}
{{else if eq .QueryWhere ">="}}		if input.{{.GoName}} != 0 {
			query = query.Where("{{.Name}} >= ?", input.{{.GoName}})
		}
{{else if eq .QueryWhere "<"}}		if input.{{.GoName}} != 0 {
			query = query.Where("{{.Name}} < ?", input.{{.GoName}})
		}
{{else if eq .QueryWhere "<="}}		if input.{{.GoName}} != 0 {
			query = query.Where("{{.Name}} <= ?", input.{{.GoName}})
		}
{{else if eq .GoType "string"}}		if input.{{.GoName}} != "" {
			query = query.Where("{{.Name}}", input.{{.GoName}})
		}
{{else if or (eq .GoType "int") (eq .GoType "int64") (eq .GoType "float64")}}		if input.{{.GoName}} != 0 {
			query = query.Where("{{.Name}}", input.{{.GoName}})
		}
{{end}}{{end}}		return query
	}

	total, err := buildQuery().Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.{{.EntityName}}Item, 0)
	query := buildQuery(){{range .SortColumns}}.OrderAsc("{{.Name}}"){{end}}{{if not .SortColumns}}.OrderDesc("id"){{end}}
	if err := query.Page(input.Page, input.PageSize).Scan(&items); err != nil {
		return nil, err
	}
	return &model.{{.EntityName}}ListOutput{Items: items, Total: total}, nil
}

// Detail 按 id 取当前租户的一条记录，作编辑表单的初值；列表只返回进列表的字段，不能拿列表行当初值。
func (s *s{{.EntityName}}) Detail(ctx context.Context, id int64) (*model.{{.EntityName}}DetailOutput, error) {
	var detail *model.{{.EntityName}}DetailOutput
	if err := dao.{{.EntityName}}.Ctx(ctx).
		Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Scan(&detail); err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, inputerror.Invalid("relations.record_missing")
	}
	return detail, nil
}

// Edit 只写编辑表单里的字段（EditColumns），其他列不动；编辑时前端用 Detail 的完整数据作初值，提交的就是库里的现值或改后的值。
func (s *s{{.EntityName}}) Edit(ctx context.Context, input model.{{.EntityName}}EditInput) error {
	if input.Id > 0 {
		_, err := dao.{{.EntityName}}.Ctx(ctx).
			Where(do.{{.EntityName}}{Id: input.Id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Data(do.{{.EntityName}}{ {{range .EditColumns}}
				{{.GoName}}: input.{{.GoName}},{{end}}
				UpdatedBy: bizctx.UserID(ctx),
			}).Update()
		return err
	}
	_, err := dao.{{.EntityName}}.Ctx(ctx).Data(do.{{.EntityName}}{
		Id: snowflake.GenID(),
		TenantId: bizctx.TenantIDOrDefault(ctx),{{range .EditColumns}}
		{{.GoName}}: input.{{.GoName}},{{end}}
		CreatedBy: bizctx.UserID(ctx),
	}).Insert()
	return err
}

func (s *s{{.EntityName}}) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := dao.{{.EntityName}}.Ctx(ctx).
			Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Data(do.{{.EntityName}}{DeletedBy: bizctx.UserID(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.{{.EntityName}}.Ctx(ctx).
			Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}
{{if .HasStatus}}
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, id int64, status {{.Status.GoType}}) error {
	_, err := dao.{{.EntityName}}.Ctx(ctx).
		Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Data(do.{{.EntityName}}{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
		Update()
	return err
}
{{end}}
