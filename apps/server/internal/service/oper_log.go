package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sOperLog struct{}

var operLogService = &sOperLog{}

func OperLog() *sOperLog {
	return operLogService
}

// List 获取操作日志分页列表
func (s *sOperLog) List(ctx context.Context, req *v1.OperLogListReq) (*v1.OperLogListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Title != "" {
		where += fmt.Sprintf(" AND title ILIKE $%d", argIdx)
		args = append(args, "%"+req.Title+"%")
		argIdx++
	}
	if req.Username != "" {
		where += fmt.Sprintf(" AND username ILIKE $%d", argIdx)
		args = append(args, "%"+req.Username+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.BeginTime != "" {
		where += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, req.BeginTime)
		argIdx++
	}
	if req.EndTime != "" {
		where += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, req.EndTime)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_oper_log WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, title, method, url, ip, user_agent, req_body, resp_body, status, duration, user_id, username, created_at FROM shared.sys_oper_log WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.OperLogItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.OperLogItem{}
	}

	return &v1.OperLogListRes{Items: result, Total: total}, nil
}

// Delete 删除操作日志
func (s *sOperLog) Delete(ctx context.Context, ids []int64) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM shared.sys_oper_log WHERE id=$1 AND tenant_id=$2`,
			id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean 清空操作日志
func (s *sOperLog) Clean(ctx context.Context) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`DELETE FROM shared.sys_oper_log WHERE tenant_id=$1`,
		tenantId,
	)
	return err
}
