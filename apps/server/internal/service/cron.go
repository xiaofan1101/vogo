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

type sCron struct{}

var cronService = &sCron{}

func Cron() *sCron {
	return cronService
}

// List 获取定时任务分页列表
func (s *sCron) List(ctx context.Context, req *v1.CronListReq) (*v1.CronListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.GroupName != "" {
		where += fmt.Sprintf(" AND group_name = $%d", argIdx)
		args = append(args, req.GroupName)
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
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_cron WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, remark, created_at FROM shared.sys_cron WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.CronItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.CronItem{}
	}

	return &v1.CronListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新定时任务
func (s *sCron) Edit(ctx context.Context, req *v1.CronEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_cron SET name=$1, group_name=$2, invoke_target=$3, cron_expression=$4, misfire_policy=$5, concurrent=$6, status=$7, sort=$8, remark=$9, updated_by=$10, updated_at=$11 WHERE id=$12 AND tenant_id=$13 AND deleted_at IS NULL`,
			req.Name, req.GroupName, req.InvokeTarget, req.CronExpression, req.MisfirePolicy, req.Concurrent, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return err
		}
		// 同步更新引擎调度
		CronEngine().RemoveTask(req.Id)
		if req.Status == consts.StatusEnabled {
			_ = CronEngine().AddTask(ctx, req.Id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
		}
		return nil
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		id, tenantId, req.Name, req.GroupName, req.InvokeTarget, req.CronExpression, req.MisfirePolicy, req.Concurrent, req.Status, req.Sort, req.Remark, userId, now,
	)
	if err != nil {
		return err
	}
	if req.Status == consts.StatusEnabled {
		_ = CronEngine().AddTask(ctx, id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
	}
	return nil
}

// Delete 删除定时任务
func (s *sCron) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_cron SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
		CronEngine().RemoveTask(id)
	}
	return nil
}

// SetStatus 修改定时任务状态
func (s *sCron) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE shared.sys_cron SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	if err != nil {
		return err
	}

	if status == consts.StatusEnabled {
		var task struct {
			Name           string `json:"name"`
			InvokeTarget   string `json:"invoke_target"`
			CronExpression string `json:"cron_expression"`
			Concurrent     bool   `json:"concurrent"`
		}
		err = g.DB().Ctx(ctx).Raw(
			"SELECT name, invoke_target, cron_expression, concurrent FROM shared.sys_cron WHERE id = $1 AND tenant_id = $2",
			id, tenantId,
		).Scan(&task)
		if err == nil && task.Name != "" {
			_ = CronEngine().AddTask(ctx, id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent)
		}
	} else {
		CronEngine().RemoveTask(id)
	}

	return nil
}
