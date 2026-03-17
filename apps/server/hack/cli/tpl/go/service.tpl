package service

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/v1"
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
	if req.Status > 0 {
		query = query.Where("status", req.Status)
	}
	res.Total, err = query.Count()
	if err != nil {
		return nil, err
	}
	err = query.Page(req.Page, req.PageSize).OrderDesc("id").Scan(&res.Items)
	return
}

// Edit {{.Comment}}新增/编辑
func (s *s{{.EntityName}}) Edit(ctx context.Context, req *v1.{{.EntityName}}EditReq) error {
	data := g.Map{ {{range .BizColumns}}
		"{{.Name}}": req.{{toPascal .Name}},{{end}}
		"status": req.Status,
		"remark": req.Remark,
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

// SetStatus {{.Comment}}状态变更
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").Where("id", id).Data(g.Map{"status": status}).Update()
	return err
}
