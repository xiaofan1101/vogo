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

	where := "l.tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Title != "" {
		where += fmt.Sprintf(" AND l.title ILIKE $%d", argIdx)
		args = append(args, "%"+req.Title+"%")
		argIdx++
	}
	if req.Username != "" {
		where += fmt.Sprintf(" AND l.username ILIKE $%d", argIdx)
		args = append(args, "%"+req.Username+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND l.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.BeginTime != "" {
		where += fmt.Sprintf(" AND l.created_at >= $%d", argIdx)
		args = append(args, req.BeginTime)
		argIdx++
	}
	if req.EndTime != "" {
		where += fmt.Sprintf(" AND l.created_at <= $%d", argIdx)
		args = append(args, req.EndTime)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	dataScopeWhere, dataScopeArgs, nextArgIdx := buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        "l",
		UserIdColumn: "user_id",
	}, dataScope, argIdx)
	where += dataScopeWhere
	args = append(args, dataScopeArgs...)
	argIdx = nextArgIdx

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_log l WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT l.id, l.title, l.method, l.url, l.ip, l.user_agent, l.request_body, l.response_body, l.status, l.duration, l.user_id, l.username, l.created_at FROM sys_log l WHERE %s ORDER BY l.created_at DESC, l.id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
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
			`DELETE FROM sys_log WHERE id=$1 AND tenant_id=$2`,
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
		`DELETE FROM sys_log WHERE tenant_id=$1`,
		tenantId,
	)
	return err
}
