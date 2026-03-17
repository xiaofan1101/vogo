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

type sDictData struct{}

var dictDataService = &sDictData{}

func DictData() *sDictData {
	return dictDataService
}

// List 获取字典数据分页列表
func (s *sDictData) List(ctx context.Context, req *v1.DictDataListReq) (*v1.DictDataListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.DictType != "" {
		where += fmt.Sprintf(" AND dict_type = $%d", argIdx)
		args = append(args, req.DictType)
		argIdx++
	}
	if req.Label != "" {
		where += fmt.Sprintf(" AND label ILIKE $%d", argIdx)
		args = append(args, "%"+req.Label+"%")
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
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_dict_data WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, dict_type, label, value, css_class, list_class, is_default, status, sort, remark, created_at FROM shared.sys_dict_data WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.DictDataItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.DictDataItem{}
	}

	return &v1.DictDataListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新字典数据
func (s *sDictData) Edit(ctx context.Context, req *v1.DictDataEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_dict_data SET dict_type=$1, label=$2, value=$3, css_class=$4, list_class=$5, is_default=$6, status=$7, sort=$8, remark=$9, updated_by=$10, updated_at=$11 WHERE id=$12 AND tenant_id=$13 AND deleted_at IS NULL`,
			req.DictType, req.Label, req.Value, req.CssClass, req.ListClass, req.IsDefault, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, css_class, list_class, is_default, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		id, tenantId, req.DictType, req.Label, req.Value, req.CssClass, req.ListClass, req.IsDefault, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除字典数据
func (s *sDictData) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_dict_data SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改字典数据状态
func (s *sDictData) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE shared.sys_dict_data SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	return err
}

// GetByType 根据字典类型获取字典数据列表
func (s *sDictData) GetByType(ctx context.Context, dictType string) ([]v1.DictDataItem, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	var result []v1.DictDataItem
	err := g.DB().Ctx(ctx).Raw(
		"SELECT id, dict_type, label, value, css_class, list_class, is_default, status, sort, remark, created_at FROM shared.sys_dict_data WHERE tenant_id = $1 AND dict_type = $2 AND status = 1 AND deleted_at IS NULL ORDER BY sort ASC, id ASC",
		tenantId, dictType,
	).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.DictDataItem{}
	}
	return result, nil
}
