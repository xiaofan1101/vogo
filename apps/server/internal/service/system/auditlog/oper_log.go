package auditlog

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

type sOperLog struct{}

var operLogService = &sOperLog{}

func OperLog() *sOperLog {
	return operLogService
}

// List 获取操作日志分页列表
func (s *sOperLog) List(ctx context.Context, req *model.OperLogListInput) (*model.OperLogListOutput, error) {
	if err := validateOperationLogModule(req.Module); err != nil {
		return nil, err
	}
	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "monitor:oper-log", req)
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
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId)
		model = applyOperationLogModuleFilter(ctx, model, req.Module)
		model = applyOperationLogTargetFilter(model, req.Target)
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
		return systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{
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
		Fields("l.id, l.title, l.text_params, l.method, l.url, l.ip, l.user_agent, l.request_body, l.response_body, l.change_detail, l.target_type, l.target_ids, l.trace_id, l.status, l.duration, l.user_id, l.username, l.created_at").
		Order("l.created_at DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.OperLogItem{}
	}
	localizeOperationLogItems(ctx, result)

	return &model.OperLogListOutput{Items: result, Total: total}, nil
}

// Delete 删除操作日志；只删除操作人数据范围内、已结束、没有变更记录的日志，与列表可见范围一致。
// 记着操作对象和变更前后的日志（平台操作、角色权限等）不能手动删除，只按保留天数自动清理。
func (s *sOperLog) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return s.deleteInScope(ctx, ids)
}

// Clean 清空操作人数据范围内已结束、没有变更记录的操作日志。
func (s *sOperLog) Clean(ctx context.Context) error {
	return s.deleteInScope(ctx, nil)
}

// deleteInScope 删除数据范围内（ids 为 nil 时为全部）已结束的操作日志；按主键分批删除，大租户清空时每条语句也在请求语句超时内完成。
func (s *sOperLog) deleteInScope(ctx context.Context, ids []int64) error {
	tenantId := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		visible := func() *gdb.Model {
			model := dao.SysLog.Ctx(ctx).TX(tx).As("l").Fields("l.id").
				Where("l.tenant_id", tenantId).WhereIn("l.status", []int{1, 2}).
				Where("l.change_detail = '[]'::jsonb")
			if ids != nil {
				model = model.WhereIn("l.id", ids)
			}
			return systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}, dataScope)
		}
		candidates := func() *gdb.Model {
			model := dao.SysLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId)
			if ids != nil {
				model = model.WhereIn("id", ids)
			}
			return model
		}
		_, err = deleteLogsInIDBatches(candidates, func(span logIDRange) (int64, error) {
			result, err := dao.SysLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).
				Where("id > ? AND id <= ?", span.After, span.Through).
				Where("id IN (?)", visible().Where("l.id > ? AND l.id <= ?", span.After, span.Through)).
				Delete()
			if err != nil {
				return 0, err
			}
			return result.RowsAffected()
		})
		return err
	})
}
