package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
)

type sOperLog struct{}

var operLogService = &sOperLog{}

func OperLog() *sOperLog {
	return operLogService
}

// List 获取操作日志分页列表
func (s *sOperLog) List(ctx context.Context, req *v1.OperLogListReq) (*v1.OperLogListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLog.Ctx(ctx).As("l").Where("l.tenant_id", tenantId)
		if req.Title != "" {
			model = model.Where("l.title ILIKE ?", "%"+req.Title+"%")
		}
		if req.Username != "" {
			model = model.Where("l.username ILIKE ?", "%"+req.Username+"%")
		}
		if req.Status > 0 {
			model = model.Where("l.status", req.Status)
		}
		if req.BeginTime != "" {
			model = model.Where("l.created_at >= ?", req.BeginTime)
		}
		if req.EndTime != "" {
			model = model.Where("l.created_at <= ?", req.EndTime)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "l",
			UserIdColumn: "user_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []v1.OperLogItem
	if err := buildModel().
		Fields("l.id, l.title, l.method, l.url, l.ip, l.user_agent, l.request_body, l.response_body, l.status, l.duration, l.user_id, l.username, l.created_at").
		Order("l.created_at DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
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
		_, err := dao.SysLog.Ctx(ctx).Where(do.SysLog{Id: id, TenantId: tenantId}).Delete()
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean 清空操作日志
func (s *sOperLog) Clean(ctx context.Context) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	_, err := dao.SysLog.Ctx(ctx).Where(do.SysLog{TenantId: tenantId}).Delete()
	return err
}
