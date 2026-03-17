package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sDictType struct{}

var dictTypeService = &sDictType{}

func DictType() *sDictType {
	return dictTypeService
}

// List 获取字典类型分页列表
func (s *sDictType) List(ctx context.Context, req *v1.DictTypeListReq) (*v1.DictTypeListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Type != "" {
		where += fmt.Sprintf(" AND type ILIKE $%d", argIdx)
		args = append(args, "%"+req.Type+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_dict_type WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, type, status, sort, remark, created_at FROM shared.sys_dict_type WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.DictTypeItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.DictTypeItem{}
	}

	return &v1.DictTypeListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新字典类型
func (s *sDictType) Edit(ctx context.Context, req *v1.DictTypeEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_dict_type SET name=$1, type=$2, status=$3, sort=$4, remark=$5, updated_by=$6, updated_at=$7 WHERE id=$8 AND tenant_id=$9 AND deleted_at IS NULL`,
			req.Name, req.Type, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, tenantId, req.Name, req.Type, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除字典类型
func (s *sDictType) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_dict_type SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改字典类型状态
func (s *sDictType) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE shared.sys_dict_type SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	return err
}
