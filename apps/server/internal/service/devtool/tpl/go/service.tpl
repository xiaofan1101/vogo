// vogo:generated

package {{.ModulePath}}

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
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
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), items, func(item *model.{{.EntityName}}Item) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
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
// 要编辑的记录已被删除时报错，不能当作保存成功。
func (s *s{{.EntityName}}) Edit(ctx context.Context, input model.{{.EntityName}}EditInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if input.Id > 0 {
			result, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
				Where(do.{{.EntityName}}{Id: input.Id, TenantId: tenantID}).
				Data(do.{{.EntityName}}{ {{range .EditColumns}}
					{{.GoName}}: input.{{.GoName}},{{end}}
					UpdatedBy: userID,
				}).Update()
			return pgmodel.RequireAffected(result, err, 1, "relations.record_missing")
		}
		_, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).Data(do.{{.EntityName}}{
			Id: snowflake.GenID(),
			TenantId: tenantID,{{range .EditColumns}}
			{{.GoName}}: input.{{.GoName}},{{end}}
			CreatedBy: userID,
		}).Insert()
		return err
	})
}

// Delete 逐条锁住记录、检查有没有别的数据还引用它，再记下删除人并软删除；已经不在的记录跳过。
func (s *s{{.EntityName}}) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			row, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
				Where(do.{{.EntityName}}{Id: id, TenantId: tenantID}).
				Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				continue
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "{{.Table}}", id, true); err != nil {
				return err
			}
			if _, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
				Where(do.{{.EntityName}}{Id: id, TenantId: tenantID}).
				Data(do.{{.EntityName}}{DeletedBy: bizctx.UserID(ctx)}).
				Update(); err != nil {
				return err
			}
			if _, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
				Where(do.{{.EntityName}}{Id: id, TenantId: tenantID}).
				Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}
{{if .HasStatus}}
// SetStatus 批量改状态；有记录已被删除时整批不改。
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, ids []int64, status {{.Status.GoType}}) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
			Where(do.{{.EntityName}}{TenantId: tenantID}).
			WhereIn("id", ids).
			Data(do.{{.EntityName}}{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, len(ids), "relations.record_missing")
	})
}
{{end}}