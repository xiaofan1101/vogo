package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

type sOperLog struct{}

var operLogService = &sOperLog{}

func OperLog() *sOperLog {
	return operLogService
}

// List 获取操作日志分页列表
func (s *sOperLog) List(ctx context.Context, req *model.OperLogListInput) (*model.OperLogListOutput, error) {
	ctx, policyErr := PrepareExportReadContext(ctx, "monitor:oper-log", req)
	if policyErr != nil {
		return nil, policyErr
	}

	tenantId := bizctx.TenantID(ctx)
	var output *model.OperLogListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.ListTx(ctx, tx, tenantId, req)
		return err
	})
	return output, err
}

func (s *sOperLog) ListTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.OperLogListInput) (*model.OperLogListOutput, error) {
	dataScope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId)
		if req.Title != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.title ILIKE ?"), "%"+req.Title+"%")
		}
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.username ILIKE ?"), "%"+req.Username+"%")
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
		return ApplyDataScopeModelCondition(model, DataScopeColumns{
			Alias:        "l",
			UserIdColumn: "user_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []model.OperLogItem
	if err := buildModel().
		Fields("l.id, l.title, l.method, l.url, l.ip, l.user_agent, l.request_body, l.response_body, l.status, l.duration, l.user_id, l.username, l.created_at").
		Order("l.created_at DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.OperLogItem{}
	}

	return &model.OperLogListOutput{Items: result, Total: total}, nil
}

// Delete 删除操作日志
func (s *sOperLog) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantID(ctx)

	for _, id := range ids {
		_, err := dao.SysLog.Ctx(ctx).Where(do.SysLog{Id: id, TenantId: tenantId}).WhereIn("status", []int{1, 2}).Delete()
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean 清空操作日志
func (s *sOperLog) Clean(ctx context.Context) error {
	tenantId := bizctx.TenantID(ctx)

	_, err := dao.SysLog.Ctx(ctx).Where(do.SysLog{TenantId: tenantId}).WhereIn("status", []int{1, 2}).Delete()
	return err
}
