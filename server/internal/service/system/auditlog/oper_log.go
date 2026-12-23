package auditlog

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

type OperLogService struct{}

func NewOperLogService() *OperLogService { return &OperLogService{} }

// List 获取操作日志分页列表
func (s *OperLogService) List(ctx context.Context, req *model.OperLogListInput) (*model.OperLogListOutput, error) {
	if err := validateOperationLogModule(req.Module); err != nil {
		return nil, err
	}
	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "security:oper-log", req)
	if policyErr != nil {
		return nil, policyErr
	}
	// 页面列表：总数先数到上限，真实总数由页面再请求一次（导出复用 ListTx，不带这个标记）。
	ctx = pgmodel.WithCappedListTotal(ctx)

	tenantId := bizctx.TenantID(ctx)
	var output *model.OperLogListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.ListTx(ctx, tx, tenantId, req)
		return err
	})
	return output, err
}

func (s *OperLogService) ListTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.OperLogListInput) (*model.OperLogListOutput, error) {
	createdAt, err := listfilter.ParseInclusiveTimeRange(req.BeginTime, req.EndTime)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId)
		model = applyOperationLogModuleFilter(ctx, model, req.Module)
		model = applyOperationLogTargetFilter(model, req.Target)
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.username ILIKE ?"), pgmodel.LikeContains(req.Username))
		}
		if req.Status > 0 {
			model = model.Where("l.status", req.Status)
		}
		model = createdAt.Apply(model, "l.created_at")
		return applyLogAccountScope(ctx, tx, model, tenantId, dataScope)
	}

	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}

	order := listfilter.Order(ctx, "operLog", "l.", "l.created_at DESC, l.id DESC")
	page, err := pgmodel.LargePage(buildModel(), "l.id", order, pgmodel.ListPage{Page: req.Page, Size: req.PageSize, Total: total, TotalCapped: totalCapped})
	if err != nil {
		return nil, err
	}
	var result []model.OperLogItem
	if err := page.Fields("l.id, l.title, l.text_params, l.method, l.url, l.ip, l.user_agent, l.request_body, l.response_body, l.change_detail, l.target_type, l.target_ids, l.trace_id, l.status, l.duration, l.user_id, l.username, l.created_at").
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.OperLogItem{}
	}
	localizeOperationLogItems(ctx, result)

	return &model.OperLogListOutput{Items: result, Total: total, TotalCapped: totalCapped}, nil
}
