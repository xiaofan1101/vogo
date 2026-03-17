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

type sConfig struct{}

var configService = &sConfig{}

func Config() *sConfig {
	return configService
}

// List 获取系统配置分页列表
func (s *sConfig) List(ctx context.Context, req *v1.ConfigListReq) (*v1.ConfigListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Key != "" {
		where += fmt.Sprintf(" AND key ILIKE $%d", argIdx)
		args = append(args, "%"+req.Key+"%")
		argIdx++
	}
	if req.GroupName != "" {
		where += fmt.Sprintf(" AND group_name = $%d", argIdx)
		args = append(args, req.GroupName)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_config WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, group_name, name, key, value, type, status, sort, remark, created_at FROM shared.sys_config WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.ConfigItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.ConfigItem{}
	}

	return &v1.ConfigListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新系统配置
func (s *sConfig) Edit(ctx context.Context, req *v1.ConfigEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_config SET group_name=$1, name=$2, key=$3, value=$4, type=$5, status=$6, sort=$7, remark=$8, updated_by=$9, updated_at=$10 WHERE id=$11 AND tenant_id=$12 AND deleted_at IS NULL`,
			req.GroupName, req.Name, req.Key, req.Value, req.Type, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, tenantId, req.GroupName, req.Name, req.Key, req.Value, req.Type, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除系统配置
func (s *sConfig) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_config SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetByKey 根据键获取配置值
func (s *sConfig) GetByKey(ctx context.Context, key string) (string, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	val, err := g.DB().Ctx(ctx).Raw(
		"SELECT value FROM shared.sys_config WHERE tenant_id = $1 AND key = $2 AND status = 1 AND deleted_at IS NULL",
		tenantId, key,
	).Value()
	if err != nil {
		return "", err
	}
	return val.String(), nil
}
