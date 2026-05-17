package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sTenantPackage struct{}

var tenantPackageService = &sTenantPackage{}

func TenantPackage() *sTenantPackage {
	return tenantPackageService
}

// List 获取套餐分页列表
func (s *sTenantPackage) List(ctx context.Context, req *v1.TenantPackageListReq) (*v1.TenantPackageListRes, error) {
	where := "tp.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if req.Name != "" {
		where += fmt.Sprintf(" AND tp.name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Code != "" {
		where += fmt.Sprintf(" AND tp.code ILIKE $%d", argIdx)
		args = append(args, "%"+req.Code+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND tp.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant_package tp WHERE "+where, countArgs...,
	).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表（含关联租户数）
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT tp.id, tp.name, tp.code, tp.max_users, tp.max_storage, tp.max_apps,
		       tp.status, tp.sort, tp.remark, tp.created_at,
		       COALESCE(tc.cnt, 0) AS tenant_count
		FROM public.tenant_package tp
		LEFT JOIN (
			SELECT package_id, COUNT(*) AS cnt
			FROM public.tenant
			WHERE deleted_at IS NULL
			GROUP BY package_id
		) tc ON tc.package_id = tp.id
		WHERE %s
		ORDER BY tp.sort ASC, tp.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.TenantPackageItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.TenantPackageItem{}
	}

	return &v1.TenantPackageListRes{Items: result, Total: total}, nil
}

// Detail 获取套餐详情
func (s *sTenantPackage) Detail(ctx context.Context, id string) (*v1.TenantPackageDetailRes, error) {
	var result v1.TenantPackageDetailRes
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, name, code, max_users, max_storage, max_apps, menu_ids, status, sort, remark, created_at
		 FROM public.tenant_package WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&result)
	if err != nil {
		return nil, err
	}
	// 解析 menu_ids JSON
	if result.MenuIds == nil {
		result.MenuIds = []int64{}
	}
	return &result, nil
}

// Edit 创建或更新套餐
func (s *sTenantPackage) Edit(ctx context.Context, req *v1.TenantPackageEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if err := ensurePackageMenuIdsAssignable(ctx, req.MenuIds); err != nil {
		return err
	}

	menuIdsJson, _ := gjson.New(req.MenuIds).ToJsonString()

	if req.Id != "" {
		// 更新
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant_package
			 SET name=$1, code=$2, max_users=$3, max_storage=$4, max_apps=$5,
			     menu_ids=$6, status=$7, sort=$8, remark=$9, updated_by=$10, updated_at=$11
			 WHERE id=$12 AND deleted_at IS NULL`,
			req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
			menuIdsJson, req.Status, req.Sort, req.Remark, userId, now, req.Id,
		)
		return err
	}

	// 创建
	id := fmt.Sprintf("%d", utility.GenID())
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, max_apps, menu_ids, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
		menuIdsJson, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除套餐
func (s *sTenantPackage) Delete(ctx context.Context, ids []string) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		// 检查是否有关联的启用中租户
		countVal, err := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM public.tenant WHERE package_id = $1 AND status = 1 AND deleted_at IS NULL`, id,
		).Value()
		if err != nil {
			return err
		}
		if countVal.Int() > 0 {
			return fmt.Errorf("套餐下存在启用中的租户，无法删除")
		}

		_, err = g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant_package SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND deleted_at IS NULL`,
			userId, now, id,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改套餐状态
func (s *sTenantPackage) SetStatus(ctx context.Context, id string, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	// 停用时检查是否有关联的启用中租户
	if status == consts.StatusDisabled {
		countVal, err := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM public.tenant WHERE package_id = $1 AND status = 1 AND deleted_at IS NULL`, id,
		).Value()
		if err != nil {
			return err
		}
		if countVal.Int() > 0 {
			return fmt.Errorf("套餐下存在启用中的租户，请先处理后再停用")
		}
	}

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE public.tenant_package SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND deleted_at IS NULL`,
		status, userId, now, id,
	)
	return err
}
