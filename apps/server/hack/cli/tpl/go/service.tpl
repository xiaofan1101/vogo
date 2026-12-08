// vogo:generated

package {{.ModulePath}}

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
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
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := dao.{{.EntityName}}.Ctx(ctx).
		Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Data(do.{{.EntityName}}{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
		Update()
	return err
}
{{end}}
