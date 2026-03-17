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

type sPost struct{}

var postService = &sPost{}

func Post() *sPost {
	return postService
}

// List 获取岗位分页列表
func (s *sPost) List(ctx context.Context, req *v1.PostListReq) (*v1.PostListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	// 查询总数
	var total int
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.admin_post WHERE "+where, countArgs...).Scan(&total)
	if err != nil {
		return nil, err
	}

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, code, status, sort, remark, created_at FROM shared.admin_post WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []struct {
		Id        int64  `json:"id"`
		Name      string `json:"name"`
		Code      string `json:"code"`
		Status    int    `json:"status"`
		Sort      int    `json:"sort"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items)
	if err != nil {
		return nil, err
	}

	result := make([]v1.PostItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.PostItem{
			Id:        item.Id,
			Name:      item.Name,
			Code:      item.Code,
			Status:    item.Status,
			Sort:      item.Sort,
			Remark:    item.Remark,
			CreatedAt: item.CreatedAt,
		})
	}

	return &v1.PostListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新岗位
func (s *sPost) Edit(ctx context.Context, req *v1.PostEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.admin_post SET name=$1, code=$2, status=$3, sort=$4, remark=$5, updated_by=$6, updated_at=$7 WHERE id=$8 AND tenant_id=$9 AND deleted_at IS NULL`,
			req.Name, req.Code, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, tenantId, req.Name, req.Code, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除岗位
func (s *sPost) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.admin_post SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改岗位状态
func (s *sPost) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE shared.admin_post SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	return err
}
