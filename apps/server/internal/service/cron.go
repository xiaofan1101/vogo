package service

import (
	"context"
	"strings"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sCron struct{}

var cronService = &sCron{}

func Cron() *sCron {
	return cronService
}

func (s *sCron) RunNow(ctx context.Context, id int64) error {
	tenantId := tenantIdFromContext(ctx)
	task, err := s.loadCronTaskForRun(ctx, tenantId, id)
	if err != nil {
		return err
	}
	if task.Id == 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "定时任务不存在")
	}
	return CronEngine().RunTaskNow(ctx, tenantId, task.Name, task.InvokeTarget, 0)
}

func (s *sCron) loadCronTaskForRun(ctx context.Context, tenantId string, id int64) (*struct {
	Id           int64  `json:"id"`
	Name         string `json:"name"`
	InvokeTarget string `json:"invoke_target"`
}, error) {
	var task struct {
		Id           int64  `json:"id"`
		Name         string `json:"name"`
		InvokeTarget string `json:"invoke_target"`
	}
	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SysCron.Ctx(ctx).TX(tx).
			Fields("id, name, invoke_target").
			Where(do.SysCron{Id: id, TenantId: tenantId}).
			Scan(&task); err != nil && !isNoRowsError(err) {
			return err
		}
		return nil
	})
	return &task, err
}

func (s *sCron) LogList(ctx context.Context, req *model.CronLogListInput) (*model.CronLogListOutput, error) {
	tenantId := tenantIdFromContext(ctx)

	buildModel := func() *gdb.Model {
		model := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantId})
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		taskName := strings.TrimSpace(req.TaskName)
		invokeTarget := strings.TrimSpace(req.InvokeTarget)
		if invokeTarget != "" {
			model = model.Where(do.SysCronLog{InvokeTarget: invokeTarget})
			if taskName != "" {
				model = model.Where(do.SysCronLog{TaskName: taskName})
			}
		} else if taskName != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "task_name ILIKE ?"), "%"+taskName+"%")
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CronLogItem
	if err := buildModel().
		Fields("id, tenant_id, task_name, invoke_target, status, error, duration, started_at, finished_at, retry_of").
		Order("started_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CronLogItem{}
	}
	return &model.CronLogListOutput{Items: items, Total: total}, nil
}

func (s *sCron) LogDetail(ctx context.Context, id int64) (*model.CronLogItem, error) {
	item := &model.CronLogItem{}
	if err := dao.SysCronLog.Ctx(ctx).
		Fields("id, tenant_id, task_name, invoke_target, status, error, duration, started_at, finished_at, retry_of").
		Where(do.SysCronLog{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Scan(item); err != nil && !isNoRowsError(err) {
		return nil, err
	}
	if item.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "任务日志不存在")
	}
	return item, nil
}

func (s *sCron) RetryLog(ctx context.Context, id int64) error {
	tenantId := tenantIdFromContext(ctx)
	item, err := s.loadLogForRetry(ctx, tenantId, id)
	if err != nil {
		return err
	}
	if item.Status != 2 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "只能重试失败任务")
	}
	return CronEngine().RunTaskNow(ctx, tenantId, item.TaskName, item.InvokeTarget, item.Id)
}

func (s *sCron) loadLogForRetry(ctx context.Context, tenantId string, id int64) (*model.CronLogItem, error) {
	item := &model.CronLogItem{}
	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SysCronLog.Ctx(ctx).TX(tx).
			Fields("id, tenant_id, task_name, invoke_target, status, error, duration, started_at, finished_at, retry_of").
			Where(do.SysCronLog{Id: id, TenantId: tenantId}).
			Scan(item); err != nil && !isNoRowsError(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "任务日志不存在")
	}
	return item, nil
}

func (s *sCron) ClearLogs(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	query := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantIdFromContext(ctx)})
	query = query.WhereIn("id", ids)
	_, err = query.Delete()
	return err
}

// List 获取定时任务分页列表
func (s *sCron) List(ctx context.Context, req *model.CronListInput) (*model.CronListOutput, error) {
	createdRange, err := parseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, tenantIdFromContext(ctx), "cron", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.SysCron.Ctx(ctx).Where(do.SysCron{TenantId: tenantIdFromContext(ctx)})
		if req.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ?"), "%"+req.Name+"%")
		}
		if req.GroupName != "" {
			model = model.Where("group_name", req.GroupName)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.apply(model, "created_at")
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
		Fields("id,name,group_name,invoke_target,cron_expression,misfire_policy,concurrent,status,sort,remark,created_by,updated_by,created_at,updated_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.CronItem{}
	}
	if err := audituser.Fill(ctx, tenantIdFromContext(ctx), result, func(item *model.CronItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.CronListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新定时任务
func (s *sCron) Edit(ctx context.Context, req *model.CronEditInput) error {
	if err := validateCronInvocationScope(tenantIdFromContext(ctx), req.InvokeTarget); err != nil {
		return err
	}
	if req.Status == consts.StatusEnabled {
		if err := CronEngine().ValidateTask(ctx, req.InvokeTarget, req.CronExpression); err != nil {
			return err
		}
	}
	if req.Id > 0 {
		_, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.SysCron{
				Name:           req.Name,
				GroupName:      req.GroupName,
				InvokeTarget:   req.InvokeTarget,
				CronExpression: req.CronExpression,
				MisfirePolicy:  req.MisfirePolicy,
				Concurrent:     req.Concurrent,
				Status:         req.Status,
				Sort:           req.Sort,
				Remark:         req.Remark,
				UpdatedBy:      userIdFromContext(ctx),
			}).
			Update()
		if err != nil {
			return err
		}
		// 同步更新引擎调度
		CronEngine().RemoveTask(ctx, req.Id)
		if req.Status == consts.StatusEnabled {
			if err := CronEngine().AddTask(ctx, req.Id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent); err != nil {
				return err
			}
		}
		return nil
	}

	id := utility.GenID()
	_, err := dao.SysCron.Ctx(ctx).Data(do.SysCron{
		Id:             id,
		TenantId:       tenantIdFromContext(ctx),
		Name:           req.Name,
		GroupName:      req.GroupName,
		InvokeTarget:   req.InvokeTarget,
		CronExpression: req.CronExpression,
		MisfirePolicy:  req.MisfirePolicy,
		Concurrent:     req.Concurrent,
		Status:         req.Status,
		Sort:           req.Sort,
		Remark:         req.Remark,
		CreatedBy:      userIdFromContext(ctx),
	}).Insert()
	if err != nil {
		return err
	}
	if req.Status == consts.StatusEnabled {
		if err := CronEngine().AddTask(ctx, id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent); err != nil {
			return err
		}
	}
	return nil
}

// Delete 删除定时任务
func (s *sCron) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Data(do.SysCron{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
		CronEngine().RemoveTask(ctx, id)
	}
	return nil
}

// SetStatus 批量修改定时任务状态。
func (s *sCron) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "定时任务状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	type cronStatusTask struct {
		Id             int64  `json:"id"`
		Name           string `json:"name"`
		InvokeTarget   string `json:"invoke_target"`
		CronExpression string `json:"cron_expression"`
		Concurrent     bool   `json:"concurrent"`
	}
	tasks := make([]cronStatusTask, 0, len(ids))
	if status == consts.StatusEnabled {
		if err := dao.SysCron.Ctx(ctx).
			Fields("id,name,invoke_target,cron_expression,concurrent").
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			WhereIn("id", ids).Order("id ASC").
			Scan(&tasks); err != nil {
			return err
		}
		if len(tasks) != len(ids) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "部分定时任务不存在")
		}
		for _, task := range tasks {
			if err := validateCronInvocationScope(tenantIdFromContext(ctx), task.InvokeTarget); err != nil {
				return err
			}
			if err := CronEngine().ValidateTask(ctx, task.InvokeTarget, task.CronExpression); err != nil {
				return err
			}
		}
	}

	result, err := dao.SysCron.Ctx(ctx).
		Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
		WhereIn("id", ids).
		Data(do.SysCron{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "部分定时任务不存在")
	}

	for _, id := range ids {
		CronEngine().RemoveTask(ctx, id)
	}
	if status == consts.StatusEnabled {
		for _, task := range tasks {
			if err := CronEngine().AddTask(ctx, task.Id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent); err != nil {
				return err
			}
		}
	}

	return nil
}
