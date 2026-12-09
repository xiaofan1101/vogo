package cron

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type sCron struct{}

var cronService = &sCron{}

func Cron() *sCron {
	return cronService
}

// cronLogItemFields 是任务日志列表和详情共用的字段。
const cronLogItemFields = "id, tenant_id, task_id, task_name, invoke_target, trigger_kind, status, error, text_params, duration, created_at, started_at, finished_at, retry_of, confirmed_by, confirmed_at, confirm_remark"

// cronLogRow 是读出的任务日志：error 存编码，TextParams 是它的参数，只用来渲染，不返回给接口。
type cronLogRow struct {
	model.CronLogItem
	TextParams string
}

// item 按查看人的语言渲染失败原因。
func (row cronLogRow) item(ctx context.Context) model.CronLogItem {
	item := row.CronLogItem
	item.Error = i18n.Stored(ctx, item.Error, row.TextParams)
	return item
}

func (s *sCron) LogList(ctx context.Context, req *model.CronLogListInput) (*model.CronLogListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)

	buildModel := func() *gdb.Model {
		model := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantId})
		if req.TaskId > 0 {
			model = model.Where(do.SysCronLog{TaskId: req.TaskId})
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		// 日志保存执行时的任务名称和调用目标，任务删除后仍可按这两项查到。
		if invokeTarget := strings.TrimSpace(req.InvokeTarget); invokeTarget != "" {
			model = model.Where(do.SysCronLog{InvokeTarget: invokeTarget})
		}
		if taskName := strings.TrimSpace(req.TaskName); taskName != "" {
			condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "task_name", i18n.SeedKeys("cron"), taskName)
			model = model.Where(condition, args...)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var rows []cronLogRow
	if err := buildModel().
		Fields(cronLogItemFields).
		Order("created_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.CronLogItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item(ctx))
	}
	return &model.CronLogListOutput{Items: items, Total: total}, nil
}

func (s *sCron) LogDetail(ctx context.Context, id int64) (*model.CronLogItem, error) {
	var row cronLogRow
	if err := dao.SysCronLog.Ctx(ctx).
		Fields(cronLogItemFields).
		Where(do.SysCronLog{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if row.Id == 0 {
		return nil, inputerror.New(consts.CodeParamInvalid, "cron.log_not_found")
	}
	item := row.item(ctx)
	return &item, nil
}

func (s *sCron) ClearLogs(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			Id     int64
			Status int
		}
		query := dao.SysCronLog.Ctx(ctx).TX(tx).Where(do.SysCronLog{TenantId: bizctx.TenantIDOrDefault(ctx)}).WhereIn("id", ids)
		if err := query.Fields("id,status").Order("id").LockUpdate().Scan(&rows); err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return inputerror.Invalid("cron.logs_partially_missing")
		}
		for _, row := range rows {
			if row.Status == cronQueued || row.Status == cronRunning {
				return inputerror.Invalid("cron.log_clear_active")
			}
		}
		_, err := query.Delete()
		return err
	})
}

// List 获取定时任务分页列表
func (s *sCron) List(ctx context.Context, req *model.CronListInput) (*model.CronListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "cron", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.SysCron.Ctx(ctx).Where(do.SysCron{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if req.Name != "" {
			condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "name", i18n.SeedKeys("cron"), req.Name)
			model = model.Where(condition, args...)
		}
		if req.GroupName != "" {
			model = model.Where("group_name", req.GroupName)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		if req.InvokeTarget != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "invoke_target ILIKE ?"), "%"+strings.TrimSpace(req.InvokeTarget)+"%")
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var result []model.CronItem
	if err := buildModel().
		Fields("id,name,group_name,invoke_target,cron_expression,misfire_policy,concurrent,status,sort,remark,created_by,updated_by,created_at,updated_at,next_trigger_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.CronItem{}
	}
	if err := fillCronLastRuns(ctx, bizctx.TenantIDOrDefault(ctx), result); err != nil {
		return nil, err
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.CronItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.CronListOutput{Items: result, Total: total}, nil
}

// fillCronLastRuns 为本页任务补上最近一次执行；日志编号按时间递增，每个任务取编号最大的一条。
func fillCronLastRuns(ctx context.Context, tenantId string, items []model.CronItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	latest := dao.SysCronLog.Ctx(ctx).Fields("MAX(id)").Where(do.SysCronLog{TenantId: tenantId}).WhereIn("task_id", ids).Group("task_id")
	var runs []struct {
		TaskId     int64       `json:"task_id"`
		Status     int         `json:"status"`
		Error      string      `json:"error"`
		TextParams string      `json:"text_params"`
		CreatedAt  *gtime.Time `json:"created_at"`
		StartedAt  *gtime.Time `json:"started_at"`
		FinishedAt *gtime.Time `json:"finished_at"`
	}
	if err := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantId}).WhereIn("id", latest).
		Fields("task_id, status, error, text_params, created_at, started_at, finished_at").Scan(&runs); err != nil {
		return err
	}
	for _, run := range runs {
		index := slices.IndexFunc(items, func(item model.CronItem) bool { return item.Id == run.TaskId })
		if index < 0 {
			continue
		}
		status := run.Status
		items[index].LastRunStatus = &status
		items[index].LastRunAt = cmp.Or(run.FinishedAt, run.StartedAt, run.CreatedAt)
		items[index].LastRunError = i18n.Stored(ctx, run.Error, run.TextParams)
	}
	return nil
}

// cronScheduleChanged 判断这次修改是否影响调度：调用目标、表达式、错过执行策略、并发和启停。
func cronScheduleChanged(task cronDefinition, next *model.CronEditInput) bool {
	return task.InvokeTarget != strings.TrimSpace(next.InvokeTarget) || task.CronExpression != strings.TrimSpace(next.CronExpression) ||
		task.MisfirePolicy != next.MisfirePolicy || task.Concurrent != next.Concurrent || task.Status != next.Status
}

// Edit writes the definition and invalidates pending/running work atomically.
func (s *sCron) Edit(ctx context.Context, req *model.CronEditInput) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	if err := validateCronInvocationScope(tenant, req.InvokeTarget); err != nil {
		return err
	}
	if req.Status != consts.StatusEnabled && req.Status != consts.StatusDisabled {
		return inputerror.Invalid("cron.task_status_invalid")
	}
	if req.MisfirePolicy != 0 && req.MisfirePolicy != 1 {
		return inputerror.Invalid("cron.misfire_policy_invalid")
	}
	if err := CronEngine().ValidateTask(ctx, req.InvokeTarget, req.CronExpression); err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		data := do.SysCron{Name: req.Name, GroupName: req.GroupName, InvokeTarget: strings.TrimSpace(req.InvokeTarget),
			CronExpression: strings.TrimSpace(req.CronExpression), MisfirePolicy: req.MisfirePolicy, Concurrent: req.Concurrent,
			Status: req.Status, Sort: req.Sort, Remark: req.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if req.Id > 0 {
			task, err := cronDefinitionTx(ctx, tx, tenant, req.Id)
			if err != nil {
				return err
			}
			if task.Id == 0 {
				return inputerror.Invalid("cron.task_not_found")
			}
			current, err := dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: req.Id}).Fields("name,remark").One()
			if err != nil {
				return err
			}
			data.Name = i18n.KeepSeedKey(current["name"].String(), req.Name)
			data.Remark = i18n.KeepSeedKey(current["remark"].String(), req.Remark)
			// 只改名称、分组、排序、备注时不影响调度，不打断排队或运行中的执行。
			if !cronScheduleChanged(task, req) {
				return cronRequireOne(dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: req.Id}).Data(data).Update())
			}
			data.DefinitionVersion = task.DefinitionVersion + 1
			if err := cronRequireOne(dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: req.Id}).Data(data).Update()); err != nil {
				return err
			}
			if err := resetCronNextTriggerTx(ctx, tx, tenant, req.Id); err != nil {
				return err
			}
			return cancelCronExecutionsTx(ctx, tx, tenant, req.Id)
		}
		data.Id, data.TenantId, data.CreatedBy, data.DefinitionVersion = snowflake.GenID(), tenant, bizctx.UserID(ctx), 1
		return cronRequireOne(dao.SysCron.Ctx(ctx).TX(tx).Data(data).Insert())
	})
}

// Delete retains historical execution snapshots, cancels queued executions and
// asks current owners to stop via the same persistent cancellation flag.
func (s *sCron) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			task, err := cronDefinitionTx(ctx, tx, tenant, id)
			if err != nil {
				return err
			}
			if task.Id == 0 {
				return inputerror.Invalid("cron.tasks_partially_missing")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "sys_cron", id, true); err != nil {
				return err
			}
			if err := cancelCronExecutionsTx(ctx, tx, tenant, id); err != nil {
				return err
			}
			query := dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: id})
			if err := cronRequireOne(query.Data(do.SysCron{DeletedBy: bizctx.UserID(ctx)}).Update()); err != nil {
				return err
			}
			if err := cronRequireOne(query.Delete()); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sCron) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.Invalid("cron.task_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			task, err := cronDefinitionTx(ctx, tx, tenant, id)
			if err != nil {
				return err
			}
			if task.Id == 0 {
				return inputerror.Invalid("cron.tasks_partially_missing")
			}
			if err := validateCronInvocationScope(tenant, task.InvokeTarget); err != nil {
				return err
			}
			if status == consts.StatusEnabled {
				if err := CronEngine().ValidateTask(ctx, task.InvokeTarget, task.CronExpression); err != nil {
					return err
				}
			}
			if task.Status == status {
				continue
			}
			if err := cronRequireOne(dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: id}).Data(do.SysCron{
				Status: status, UpdatedBy: bizctx.UserID(ctx), DefinitionVersion: task.DefinitionVersion + 1,
			}).Update()); err != nil {
				return err
			}
			if err := resetCronNextTriggerTx(ctx, tx, tenant, id); err != nil {
				return err
			}
			if err := cancelCronExecutionsTx(ctx, tx, tenant, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func resetCronNextTriggerTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	return cronRequireOne(dao.SysCron.Ctx(ctx).TX(tx).Where(do.SysCron{TenantId: tenant, Id: id}).Data("next_trigger_at", gdb.Raw("NULL")).Update())
}
