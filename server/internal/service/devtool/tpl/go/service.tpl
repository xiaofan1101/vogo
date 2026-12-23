// vogo:generated

package {{.ModulePath}}

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"{{if .HasEditArray}}
    "github.com/gogf/gf/v2/encoding/gjson"{{end}}

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	{{if .HasFieldChecks}}"vogo/internal/library/genfield"{{end}}
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"{{if .EditReferences}}
    systemrecycle "vogo/internal/service/system/recycle"{{end}}{{if or .HasAttachmentReference .HasListAttachment .HasEditAttachment}}
    systemattachment "vogo/internal/service/system/attachment"{{end}}
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type {{.EntityName}}Service struct{}

func New{{.EntityName}}Service() *{{.EntityName}}Service {
 return &{{.EntityName}}Service{}
}

// init 登记这张表：租户业务表白名单（租户备份、恢复、数据导出和清理按它逐表处理）、软删除表（引用它的关系要求父记录有效），
// 回收站资源（删除的记录在页面的回收站入口里查看、恢复、永久删除；删除不级联别的表，不按删除批次恢复，列表显示、
// 按关键字搜索的列是 Fields），以及生成配置里「引用的表」指定的引用列（跨租户恢复备份时改写 ID，删除前的引用检查、
// 回收站恢复前的父记录检查和孤儿数据巡检都按它）和这张表在删除被拦的提示里的名称。
func init() {
	tenancy.RegisterGeneratedTable("{{.Table}}")
	relations.RegisterGeneratedSoftDeleteTable("{{.Table}}")
	recyclecatalog.RegisterGeneratedResource("{{.Resource}}", recyclecatalog.DeletedDataResource{
		Table: "{{.Table}}",
		Fields: []string{ {{- range $index, $col := .RecycleList}}{{if $index}}, {{end}}"{{$col.Name}}"{{end -}} },
		{{- if .HasListEditor}}
		RichText: map[string]bool{ {{range .RecycleList}}{{if .RichText}}"{{.Name}}": true,{{end}}{{end}} },
		{{- end}}
		Query: dao.{{.EntityName}}.Ctx,
		ClearAudit: func(ctx context.Context) any {
			return do.{{.EntityName}}{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
		},
	}){{range .References}}
	relations.RegisterGenerated{{if .Col.IsArray}}Array{{end}}Reference("{{$.Table}}", "{{.Col.Name}}", "{{.Parent}}"){{end}}{{if .References}}
	relations.RegisterGeneratedTableName("{{.Table}}", "{{.ReferenceTableNameKey}}"){{end}}{{if .IsTree}}
    relations.RegisterGeneratedTreeParent("{{.Table}}","{{.TreePID.Name}}"){{end}}
}

// ListQuery 为页面和后台导出使用同一租户条件、业务筛选和创建时间区间。
func (s *{{.EntityName}}Service) ListQuery(ctx context.Context, input model.{{.EntityName}}ListInput) (*gdb.Model,error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
 createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, tenantID, "{{.Resource}}", input.Filters, nil)
	if err != nil {
		return nil, err
	}{{range .QueryFields}}{{if .Col.Decimal}}
    {{- if .Range}}
    for _, bound := range []*string{input.{{.FromGoName}}, input.{{.ToGoName}}} {
        if bound != nil && !genfield.Decimal(*bound, {{.Col.Precision}}, {{.Col.Scale}}) {
            return nil, inputerror.Invalid("{{$.InvalidKey .Col}}")
        }
    }
    {{- else if .List}}
    for _, value := range input.{{.GoName}} {
        if !genfield.Decimal(value, {{.Col.Precision}}, {{.Col.Scale}}) {
            return nil, inputerror.Invalid("{{$.InvalidKey .Col}}")
        }
    }
    {{- else}}
    if input.{{.GoName}} != nil && !genfield.Decimal(*input.{{.GoName}}, {{.Col.Precision}}, {{.Col.Scale}}) {
        return nil, inputerror.Invalid("{{$.InvalidKey .Col}}")
    }
    {{- end}}{{end}}{{if and .Range (eq .Kind "time")}}
	// {{.Col.Name}} 的区间与创建时间区间同样解析：带时区偏移的 RFC 3339，起点包含、终点不包含。
	{{.Col.TsName}}Range, err := listfilter.ParseListCreatedRange(input.{{.FromGoName}}, input.{{.ToGoName}})
	if err != nil {
		return nil, err
	}{{end}}{{end}}
		query := dao.{{.EntityName}}.Ctx(ctx).Where(do.{{.EntityName}}{TenantId: tenantID})
{{range .QueryFields}}{{if .List}}		if len(input.{{.GoName}}) > 0 {
			{{if eq .Mode "?|"}}query = query.Where("jsonb_exists_any(\"{{.Col.Name}}\", ARRAY[?]::text[])", input.{{.GoName}}){{else}}query = query.Where{{if eq .Mode "IN"}}In{{else}}NotIn{{end}}("{{.Col.Name}}", input.{{.GoName}}){{end}}
		}
{{else if and .Range (eq .Kind "time")}}		query = {{.Col.TsName}}Range.{{if .Col.TimestampWithoutZone}}UTC().{{end}}Apply(query, "{{.Col.Name}}")
{{else if .Range}}		if input.{{.FromGoName}} != {{if eq .Kind "date"}}""{{else}}nil{{end}} {
			query = query.WhereGTE("{{.Col.Name}}", {{if ne .Kind "date"}}*{{end}}input.{{.FromGoName}})
		}
		if input.{{.ToGoName}} != {{if eq .Kind "date"}}""{{else}}nil{{end}} {
			query = query.{{if eq .Kind "date"}}WhereLT{{else}}WhereLTE{{end}}("{{.Col.Name}}", {{if ne .Kind "date"}}*{{end}}input.{{.ToGoName}})
		}
{{else}}		if input.{{.GoName}} != {{if eq .Kind "text"}}""{{else}}nil{{end}} {
			query = query.Where("\"{{.Col.Name}}\" {{.Operator}} ?", {{.Value}})
		}
{{end}}{{end}}		return filters.Apply(createdRange.Apply(query, "created_at")),nil
}

// List 分页查询：搜索栏的字段、「更多筛选」（listfilter/catalog.json 的 {{.Resource}} 项）和创建时间区间
// （createdFrom 包含、createdTo 不包含）。数字和布尔条件没传时不加；数字区间两端都包含，时间、日期区间终点不包含。
func (s *{{.EntityName}}Service) List(ctx context.Context, input model.{{.EntityName}}ListInput) (*model.{{.EntityName}}ListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	ctx,err:=listfilter.WithSort(ctx,"{{.Resource}}",input.SortBy,input.SortDirection)
 if err!=nil{return nil,err}
	query,err:=s.ListQuery(ctx,input)
	if err!=nil{return nil,err}
	{{- if .IsTree}}
	// 有搜索条件时不限制层级；节点回显也必须能找到尚未展开的深层记录。
	flat := input.NodeId != 0 || input.CreatedFrom != "" || input.CreatedTo != "" || (input.Filters != "" && input.Filters != "{}"){{range .QueryFields}}{{if .List}} || len(input.{{.GoName}})>0{{else if .Range}} || input.{{.FromGoName}} != {{if eq .BoundGoType "string"}}""{{else}}nil{{end}} || input.{{.ToGoName}} != {{if eq .BoundGoType "string"}}""{{else}}nil{{end}}{{else}} || input.{{.GoName}} != {{if eq .GoType "string"}}""{{else}}nil{{end}}{{end}}{{end}}
	if !flat {
		if input.Pid == 0 {
			query = query.Where("({{.TreePID.Name}} = 0 OR {{.TreePID.Name}} IS NULL)")
		} else {
			query = query.Where("{{.TreePID.Name}}",input.Pid)
		}
	}
	if input.NodeId != 0 {
		query = query.Where("id",input.NodeId)
	}
	if input.ExcludeId != 0 {
		// 在 COUNT 和分页之前排除整枝，避免搜索与按 ID 回显绕过选择限制。
		query = query.Where(`id NOT IN (
			WITH RECURSIVE branch(id) AS (
				SELECT id FROM "{{.Table}}" WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
				UNION SELECT n.id FROM "{{.Table}}" n JOIN branch b ON n."{{.TreePID.Name}}" = b.id
				WHERE n.tenant_id = ? AND n.deleted_at IS NULL
			) SELECT id FROM branch)`, tenantID, input.ExcludeId, tenantID)
	}
	{{- end}}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.{{.EntityName}}Item, 0)
	fields := `id,created_by,updated_by,created_at,updated_at{{range .ItemColumns}},"{{.Name}}"{{end}}`
	{{- if .IsTree}}
	fields += `, (SELECT p."{{.TreeTitle.Name}}" FROM "{{.Table}}" p WHERE p.tenant_id = "{{.Table}}".tenant_id
		AND p.id = "{{.Table}}"."{{.TreePID.Name}}" AND p.deleted_at IS NULL) AS tree_parent_name`
	if flat {
		fields += `, (WITH RECURSIVE ancestors(pid,title,depth) AS (
			SELECT "{{.Table}}"."{{.TreePID.Name}}", "{{.Table}}"."{{.TreeTitle.Name}}", 0
			UNION ALL
			SELECT p."{{.TreePID.Name}}", p."{{.TreeTitle.Name}}", a.depth+1
			FROM "{{.Table}}" p JOIN ancestors a ON p.id = a.pid
			WHERE p.tenant_id = "{{.Table}}".tenant_id AND p.deleted_at IS NULL AND a.depth < 63
		) SELECT string_agg(title, ' / ' ORDER BY depth DESC) FROM ancestors) AS tree_path`
	}
	{{- end}}
	order := listfilter.Order(ctx,"{{.Resource}}","",{{printf "%q" .DefaultOrder}})
	if err := pgmodel.OrderedPage(query, "id", order, input.Page, input.PageSize).Fields(fields).Scan(&items); err != nil {
		return nil, err
	}
	{{- if .IsTree}}
	// 只探测当前页的直接下级。已排除整枝后，剩余节点的直接下级至多还要排除那一枝的根。
	if len(items)>0 {
		ids := make([]int64,len(items))
		for i:=range items {ids[i]=items[i].Id}
		parents,err:=dao.{{.EntityName}}.Ctx(ctx).Where(do.{{.EntityName}}{TenantId:tenantID}).
			WhereIn("{{.TreePID.Name}}",ids).WhereNot("id",input.ExcludeId).
			Group("{{.TreePID.Name}}").Array("{{.TreePID.Name}}")
		if err!=nil{return nil,err}
		hasChildren:=make(map[int64]bool,len(parents))
		for _,parent:=range parents {hasChildren[parent.Int64()]=true}
		for i:=range items {items[i].HasChildren=hasChildren[items[i].Id]}
	}
	{{- end}}
	if err := audituser.Fill(ctx, tenantID, items, func(item *model.{{.EntityName}}Item) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
    {{- if .HasListEditor}}
    for i := range items {
        {{- if and .IsTree .TreeTitle.RichText}}
        items[i].TreePath = genfield.Summary(items[i].TreePath)
        items[i].TreeParentName = genfield.Summary(items[i].TreeParentName)
        {{- end}}
        {{- range .ItemColumns}}{{if .RichText}}
        items[i].{{.GoName}} = genfield.Summary(items[i].{{.GoName}})
        {{- end}}{{end}}
    }
    {{- end}}
    {{- if .HasListAttachment}}
    urls := make(systemattachment.ReferenceURLs)
    for i := range items {
        {{- range .ItemColumns}}{{if .IsAttachment}}
        urls.Add{{if .IsArray}}First{{end}}(items[i].{{.GoName}}, &items[i].{{.GoName}}Url, &items[i].{{.GoName}}Name)
        {{- end}}{{end}}
    }
    urls.Sign(ctx, tenantID)
    {{- end}}
	return &model.{{.EntityName}}ListOutput{Items: items, Total: total}, nil
}

// Detail 按 id 取当前租户的一条记录，作编辑表单的初值；列表只返回进列表的字段，不能拿列表行当初值。
func (s *{{.EntityName}}Service) Detail(ctx context.Context, id int64) (*model.{{.EntityName}}DetailOutput, error) {
	var detail *model.{{.EntityName}}DetailOutput
	if err := dao.{{.EntityName}}.Ctx(ctx).
		Where(do.{{.EntityName}}{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Scan(&detail); err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, inputerror.Invalid("relations.record_missing")
	}
    {{- range .EditColumns}}{{if eq .FormMode "Json"}}
    if !genfield.EditableJSON(ctx, "{{$.Resource}}", "{{.TsName}}", detail.{{.GoName}}) {
        return nil, inputerror.Invalid("{{$.InvalidKey .}}")
    }
    {{- end}}{{end}}
    {{- if .HasEditAttachment}}
    urls := make(systemattachment.ReferenceURLs)
    {{- range .EditColumns}}{{if .IsAttachment}}{{if .IsArray}}
    detail.{{.GoName}}Urls = urls.AddAll(detail.{{.GoName}})
    {{- else}}
    urls.Add(detail.{{.GoName}}, &detail.{{.GoName}}Url, nil)
    {{- end}}{{end}}{{end}}
    urls.Sign(ctx, bizctx.TenantIDOrDefault(ctx))
    {{- end}}
	return detail, nil
}

func (s *{{.EntityName}}Service) Create(ctx context.Context, input model.{{.EntityName}}CreateInput) error {
 return s.withWrite(ctx,0,input,func(ctx context.Context,tx gdb.TX,tenantID string,input model.{{.EntityName}}CreateInput{{if .EditManualOrder}}, position any{{end}}) error {
 userID:=bizctx.UserID(ctx)
 _, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).Data(do.{{.EntityName}}{
			Id: snowflake.GenID(),
			TenantId: tenantID,{{range .EditColumns}}
			{{.GoName}}: {{if eq .Name "sort"}}position{{else if .IsArray}}gjson.New(input.{{.GoName}}){{else if .Decimal}}genfield.DecimalValue(input.{{.GoName}}){{else}}input.{{.GoName}}{{end}},{{end}}
			CreatedBy: userID,
		}).Insert()
		return err
 })
}

func (s *{{.EntityName}}Service) Update(ctx context.Context, fields model.{{.EntityName}}UpdateInput) error {
 if fields.Id<=0 {return inputerror.Invalid("{{.Keys.IdRequired}}")}
 return s.withWrite(ctx,fields.Id,fields.{{.EntityName}}CreateInput,func(ctx context.Context,tx gdb.TX,tenantID string,input model.{{.EntityName}}CreateInput{{if .EditManualOrder}}, position any{{end}}) error {
 userID:=bizctx.UserID(ctx)
 {{if .HasNullableEdit}}
            // DO 的时间和 JSON 列是具体指针，不能承载 gdb.Raw("NULL")。按 DAO 列名在同一条更新里区分未提交和明确清空。
            columns:=dao.{{.EntityName}}.Columns()
            {{end}}
            result, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
				Where(do.{{.EntityName}}{Id: fields.Id, TenantId: tenantID}).
				{{if .HasNullableEdit}}OmitNilData().Data({{else}}Data(do.{{.EntityName}}{ {{end}}{{range .EditColumns}}
                    {{if $.HasNullableEdit}}columns.{{.GoName}},{{else}}{{.GoName}}:{{end}} {{if eq .Name "sort"}}position{{else if .NullablePointer}}genfield.UpdateNullable(ctx,"{{$.Resource}}","{{.TsName}}", input.{{.GoName}}){{else if .IsArray}}gjson.New(input.{{.GoName}}){{else if .Decimal}}genfield.DecimalValue(input.{{.GoName}}){{else}}input.{{.GoName}}{{end}},{{end}}
					{{if .HasNullableEdit}}columns.UpdatedBy, userID,{{else}}UpdatedBy: userID,}{{end}}).Update()
			return pgmodel.RequireAffected(result, err, 1, "relations.record_missing")
 })
}

// withWrite 在同一租户事务内校验引用、树结构和排序，再执行对应的写入。
func (s *{{.EntityName}}Service) withWrite(ctx context.Context, recordID int64, input model.{{.EntityName}}CreateInput, persist func(context.Context,gdb.TX,string,model.{{.EntityName}}CreateInput{{if .EditManualOrder}},any{{end}}) error) error {
 tenantID := bizctx.TenantIDOrDefault(ctx)

    {{- range .EditColumns}}
    {{- if .TimestampWithoutZone}}
    // 无时区列按 UTC 存储，与区间查询和驱动读取时采用的时区一致。
    if input.{{.GoName}} != nil {
        input.{{.GoName}} = input.{{.GoName}}.UTC()
    }
    {{- end}}
    {{- if .RichText}}
    if clean, ok := genfield.RichText(input.{{.GoName}}); !ok {
        return inputerror.Invalid("{{$.InvalidKey .}}")
    } else {
        input.{{.GoName}} = clean
    }
    {{- if .Required}}
    if genfield.Summary(input.{{.GoName}}) == "" { return inputerror.Invalid("{{$.RequiredKey .}}") }
    {{- end}}
    {{- end}}
    {{- if eq .FormMode "Json"}}
    if !genfield.ValidJSONSize(input.{{.GoName}}) { return inputerror.Invalid("{{$.InvalidKey .}}") }
    {{- end}}
    {{- if .Role}}
    if {{if .OptionalInteger}}input.{{.GoName}}!=nil && {{end}}!genfield.Matches("{{.Role}}", {{if .OptionalInteger}}*{{end}}input.{{.GoName}}) { return inputerror.Invalid("{{$.InvalidKey .}}") }
    {{- end}}
    {{- if .Decimal}}
    if {{if not .Required}}input.{{.GoName}} != "" && {{end}}!genfield.Decimal(input.{{.GoName}}, {{.Precision}}, {{.Scale}}) {
        return inputerror.Invalid("{{$.InvalidKey .}}")
    }
    {{- else if eq .FormMode "Rate"}}
    if input.{{.GoName}} < 0 || input.{{.GoName}} > {{index .Props "count"}} { return inputerror.Invalid("{{$.InvalidKey .}}") }
    {{- else if and (eq .FormMode "Switch") (eq .GoType "int")}}
    if input.{{.GoName}} != {{.SwitchValue true}} && input.{{.GoName}} != {{.SwitchValue false}} { return inputerror.Invalid("{{$.InvalidKey .}}") }
    {{- end}}
    {{- if .HasBounds}}
    if {{if and .Decimal (not .Required)}}input.{{.GoName}} != "" && {{end}}{{if .OptionalInteger}}input.{{.GoName}}!=nil && {{end}}!genfield.Within({{if .OptionalInteger}}*{{end}}input.{{.GoName}}, {{printf "%q" (.Bound "min")}}, {{printf "%q" (.Bound "max")}}) { return inputerror.Invalid("{{$.InvalidKey .}}") }
    {{- end}}
    {{- if .IsArray}}
    input.{{.GoName}} = pgmodel.NormalizeStringArray(input.{{.GoName}})
    {{- if .Required}}
    if len(input.{{.GoName}}) == 0 {
        return inputerror.Invalid("{{$.RequiredKey .}}")
    }
    {{- end}}
    if len(input.{{.GoName}}) > {{.ArrayLimit}} {
        return inputerror.Invalid("{{$.ArrayLimitKey .}}")
    }
    {{- end}}{{end}}
	{{if .UniqueIndexes}}err := {{else}}return {{end}}tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		{{- if .IsTree}}
		if err:=pgmodel.LockTreeChange(ctx, tx, tenantID, "{{.Table}}"); err!=nil {
			return err
		}
		{{- end}}
		{{- if .EditReferences}}
        references := []relations.ReferenceValue{ {{range .EditReferences}}
			relations.ReferenceValue{Column: "{{.Col.Name}}", {{if .Col.IsArray}}Array{{else}}Value{{end}}: input.{{.Col.GoName}}, MissingKey: "{{.MissingKey}}"},{{end}}
        }
        if err := relations.LockReferenceParentsTx(ctx, tx, "{{.Table}}", references...); err != nil {
            return err
        }
        {{- if .HasAttachmentReference}}
        if err := systemattachment.CheckReferenceAccessTx(ctx, tx, "{{.Table}}", recordID, references); err != nil {
            return err
        }
        {{- end}}
        if err := systemrecycle.CheckReferenceOptionsTx(ctx, tx, "{{.Table}}", recordID, references); err != nil {
            return err
        }
		{{- end}}
{{if and .IsTree .TreePID.IsEdit}}
		// 引用校验已经锁住直接上级。持树变更锁检查祖先与整棵子树，根和叶都计入 64 层。
		if input.{{.TreePID.GoName}} != 0 {
			ok,err := tx.Ctx(ctx).GetValue(`WITH RECURSIVE parents(id,pid,depth) AS (
				SELECT id, "{{.TreePID.Name}}", 1 FROM "{{.Table}}" WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
				UNION ALL SELECT p.id, p."{{.TreePID.Name}}", a.depth+1 FROM "{{.Table}}" p JOIN parents a ON p.id = a.pid
				WHERE p.tenant_id = ? AND p.deleted_at IS NULL AND a.depth < 64
			),
            branch(id,height) AS (
                SELECT ?::bigint,1
                UNION ALL SELECT n.id,b.height+1 FROM "{{.Table}}" n JOIN branch b ON n."{{.TreePID.Name}}"=b.id
                WHERE b.id>0 AND n.tenant_id=? AND n.deleted_at IS NULL AND b.height<64
            ) SELECT bool_or(COALESCE(pid,0) = 0) AND NOT bool_or(id = ?)
                AND max(depth)+(SELECT max(height) FROM branch)<=64 FROM parents`, tenantID, input.{{.TreePID.GoName}}, tenantID, recordID,tenantID,recordID)
			if err!=nil {return err}
			if !ok.Bool() {return inputerror.Invalid("{{.TreeCycleKey}}")}
		}
{{end}}{{if .EditManualOrder}}
 {{if or (gt .ManualOrderMinimum 0) (eq .ManualOrderLimit 0)}}
 if input.Sort != nil && (*input.Sort < {{.ManualOrderMinimum}} || *input.Sort > {{.ManualOrderLimit}}) {return inputerror.Invalid("list_filter.order_invalid")}
 {{end}}
 position,orderErr:=pgmodel.ManualOrder(dao.{{.EntityName}}.Ctx(ctx).TX(tx).Where(do.{{.EntityName}}{TenantId:tenantID}){{if and .IsTree .TreePID.IsEdit}}.Where("{{.TreePID.Name}}",input.{{.TreePID.GoName}}){{end}},input.Sort,recordID==0,{{.ManualOrderLimit}})
 if orderErr!=nil{return orderErr}
 {{if gt .ManualOrderMinimum 0}}if n,ok:=position.(int);ok && n<{{.ManualOrderMinimum}} {position={{.ManualOrderMinimum}}}{{end}}
 {{if eq .ManualOrderLimit 0}}if n,ok:=position.(int);ok && n>0 {return inputerror.Invalid("list_filter.order_full")}{{end}}
 {{end}}
return persist(ctx,tx,tenantID,input{{if .EditManualOrder}},position{{end}})

	})
    {{- if .UniqueIndexes}}
    return genfield.UniqueError(err, "{{.Table}}", map[string]string{
        {{- range $index, $key := .UniqueIndexes}}
        {{printf "%q" $index}}: "{{$key}}",
        {{- end}}
    })
    {{- end}}
}

// Delete 逐条锁住记录、检查有没有别的数据还引用它，再记下删除人并软删除；已经不在的记录跳过。
func (s *{{.EntityName}}Service) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		{{- if .IsTree}}
		if err:=pgmodel.LockTreeChange(ctx, tx, tenantID, "{{.Table}}"); err!=nil {
			return err
		}
		// 同时勾选了上级和下级时先删下级（按在树里的深度从深到浅）：按编号顺序先删上级的话，下级还在，上级会被自己的引用检查挡下。
		ordered, err := tx.Ctx(ctx).GetAll(`WITH RECURSIVE up(start_id, node_id, depth) AS (
				SELECT id, "{{.TreePID.Name}}", 0 FROM "{{.Table}}" WHERE tenant_id = ? AND id IN (?) AND deleted_at IS NULL
				UNION ALL SELECT u.start_id, p."{{.TreePID.Name}}", u.depth+1 FROM up u JOIN "{{.Table}}" p ON p.tenant_id = ? AND p.id = u.node_id
				WHERE u.depth < 64
			) SELECT start_id FROM up GROUP BY start_id ORDER BY MAX(depth) DESC, start_id`, tenantID, ids, tenantID)
		if err != nil {
			return err
		}
		ids = make([]int64, 0, len(ordered))
		for _, row := range ordered {
			ids = append(ids, row["start_id"].Int64())
		}
		{{- end}}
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
func (s *{{.EntityName}}Service) SetStatus(ctx context.Context, ids []int64, status {{.Status.GoType}}) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.{{.EntityName}}.Ctx(ctx).TX(tx).
			Where(do.{{.EntityName}}{TenantId: tenantID}).
			WhereIn("id", ids).
			Data(do.{{.EntityName}}{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, len(ids), "relations.record_missing")
	})
}
{{end}}
