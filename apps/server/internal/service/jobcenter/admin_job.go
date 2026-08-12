package jobcenter

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	coreService "vogo/internal/service"
	"vogo/utility"
)

func applyJobDataScope(ctx context.Context, model *gdb.Model, alias string) (*gdb.Model, error) {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, alias, false)
	if condition == "" {
		return model, nil
	}
	return model.Where(condition, args...), nil
}

func applyExecutionSnapshotDataScope(ctx context.Context, model *gdb.Model, alias string) (*gdb.Model, error) {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, alias, true)
	if condition == "" {
		return model, nil
	}
	return model.Where(condition, args...), nil
}

func buildJobDataScopeCondition(scope int, userID, deptID int64, deptTreeIDs []int64, alias string, historical bool) (string, []any) {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	if scope == coreService.DataScopeAll {
		return "", nil
	}
	deptExpression := prefix + "dept_id"
	creatorExpression := prefix + "created_by"
	if historical {
		deptExpression = "COALESCE(NULLIF(" + prefix + "definition_snapshot->>'deptId','')::bigint,0)"
		creatorExpression = "COALESCE(NULLIF(" + prefix + "definition_snapshot->>'createdBy','')::bigint," + prefix + "requested_by,0)"
	}
	if scope == coreService.DataScopeSelf {
		extraDepartments := uniquePositiveIDs(deptTreeIDs)
		if len(extraDepartments) == 0 {
			return creatorExpression + " = ?", []any{userID}
		}
		return "(" + creatorExpression + " = ? OR " + deptExpression + " IN(?))", []any{userID, extraDepartments}
	}
	ids := uniquePositiveIDs(append(append([]int64{}, deptTreeIDs...), deptID))
	if len(ids) == 0 {
		return deptExpression + " = 0", nil
	}
	return "(" + deptExpression + " = 0 OR " + deptExpression + " IN(?))", []any{ids}
}

func uniquePositiveIDs(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func ensureJobAccess(ctx context.Context, tenantId string, jobId int64) (*entity.JobDefinition, error) {
	model := dao.JobDefinition.Ctx(ctx).Where(do.JobDefinition{Id: jobId, TenantId: tenantId}).Where("deleted_at IS NULL")
	model, err := applyJobDataScope(ctx, model, "")
	if err != nil {
		return nil, err
	}
	var row entity.JobDefinition
	if err = optionalScanError(model.Scan(&row)); err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, permissionError("任务不存在或无权访问")
	}
	return &row, nil
}

func ensureScriptJobPermission(ctx context.Context, handlerType string) error {
	if !requiresTrustedExecution(handlerType) {
		return nil
	}
	allowed, err := coreService.Menu().HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:job:script"})
	if err != nil {
		return err
	}
	return validateScriptJobPermission(handlerType, allowed)
}

func resolveJobDeptWriteAccess(ctx context.Context, tenantId string, deptId int64) (int64, error) {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return 0, err
	}
	if scope.Scope != 1 {
		if deptId <= 0 {
			deptId = scope.DeptId
		}
		if deptId <= 0 {
			return 0, permissionError("当前用户没有可用于任务归属的部门")
		}
		allowed := deptId == scope.DeptId
		for _, id := range scope.DeptTreeIds {
			allowed = allowed || id == deptId
		}
		if !allowed {
			return 0, permissionError("无权将任务保存到该部门")
		}
	}
	if deptId == 0 {
		return 0, nil
	}
	count, err := dao.AdminDept.Ctx(ctx).Where(do.AdminDept{Id: deptId, TenantId: tenantId}).Where("deleted_at IS NULL").Count()
	if err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, inputError("任务所属部门不存在")
	}
	return deptId, nil
}

func (s *Service) JobList(ctx context.Context, input jobmodel.JobListInput) (*jobmodel.JobListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobDefinition.Ctx(ctx).As("j").LeftJoin("job_executor_group g", "g.id=j.executor_group_id AND g.tenant_id=j.tenant_id AND g.deleted_at IS NULL").
		Where("j.tenant_id", tenantId).Where("j.deleted_at IS NULL")
	var err error
	model, err = applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where("(j.name ILIKE ? OR j.code ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
	}
	if input.GroupId > 0 {
		model = model.Where("j.executor_group_id", input.GroupId)
	}
	if input.Status != "" {
		model = model.Where("j.status", input.Status)
	}
	if input.ScheduleType != "" {
		model = model.Where("j.schedule_type", input.ScheduleType)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.JobItem, 0)
	err = model.Fields(`j.id,j.executor_group_id AS group_id,COALESCE(g.name,'') AS group_name,j.code,j.name,j.schedule_type,j.cron_expression,j.timezone,j.interval_seconds,
		j.handler_type,j.handler_name,j.route_strategy,j.block_strategy,j.api_trigger_enabled,j.status,j.next_trigger_at,j.last_triggered_at,j.updated_at`).
		Order("j.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&items)
	return &jobmodel.JobListOutput{Items: items, Total: total}, err
}

func (s *Service) JobDetail(ctx context.Context, id int64) (*jobmodel.JobDetailOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	row, err := ensureJobAccess(ctx, tenantId, id)
	if err != nil {
		return nil, err
	}
	if err = ensureScriptJobPermission(ctx, row.HandlerType); err != nil {
		return nil, err
	}
	params := map[string]any{}
	if row.HandlerParams != nil {
		key, keyErr := jobpayload.Key(ctx)
		if keyErr != nil {
			return nil, keyErr
		}
		params, _, err = jobpayload.DecryptJSONObject(key, tenantId, row.Id, jobpayload.PurposeJobHandlerParams, row.HandlerParams.Map())
		if err != nil {
			return nil, err
		}
	}
	output := &jobmodel.JobDetailOutput{JobSaveInput: jobmodel.JobSaveInput{
		Id: row.Id, GroupId: row.ExecutorGroupId, DeptId: row.DeptId, Code: row.Code, Name: row.Name, Description: row.Description,
		ScheduleType: row.ScheduleType, CronExpression: row.CronExpression, Timezone: row.Timezone, IntervalSeconds: row.IntervalSeconds,
		MisfirePolicy: row.MisfirePolicy, HandlerType: row.HandlerType, HandlerName: row.HandlerName, HandlerParams: params,
		RouteStrategy: row.RouteStrategy, BlockStrategy: row.BlockStrategy, TimeoutSeconds: row.TimeoutSeconds, RetryCount: row.RetryCount,
		RetryIntervalSeconds: row.RetryIntervalSeconds, ShardCount: row.ShardCount, MaxConcurrency: row.MaxConcurrency,
		ApiTriggerEnabled: row.ApiTriggerEnabled, Enabled: row.Status == jobmodel.StatusEnabled,
	}, Status: row.Status}
	if row.CreatedAt != nil {
		output.CreatedAt = row.CreatedAt.String()
	}
	if row.UpdatedAt != nil {
		output.UpdatedAt = row.UpdatedAt.String()
	}
	var dependencies []struct {
		JobId     int64  `json:"job_id"`
		Condition string `json:"condition"`
	}
	if err = dao.JobDependency.Ctx(ctx).Fields("parent_job_id AS job_id,condition").Where(do.JobDependency{TenantId: row.TenantId, ChildJobId: row.Id, Status: jobmodel.StatusEnabled}).Where("deleted_at IS NULL").Order("sort ASC,id ASC").Scan(&dependencies); err != nil {
		return nil, err
	}
	for _, dependency := range dependencies {
		output.Dependencies = append(output.Dependencies, jobmodel.JobDependencyInput{JobId: dependency.JobId, Condition: dependency.Condition})
	}
	return output, nil
}

func (s *Service) JobSave(ctx context.Context, input jobmodel.JobSaveInput) (int64, error) {
	// The current Agent protocol dispatches built-in handler types. Keep the
	// persisted/wire field for compatibility, but do not expose a non-functional
	// custom handler name until a real handler registry exists.
	input.HandlerName = strings.TrimSpace(input.HandlerType)
	if input.HandlerParams == nil {
		input.HandlerParams = map[string]any{}
	}
	if input.Timezone == "" {
		input.Timezone = "Asia/Shanghai"
	}
	if input.MisfirePolicy == "" {
		input.MisfirePolicy = "ignore"
	}
	if input.RouteStrategy == "" {
		input.RouteStrategy = "inherit"
	}
	if input.BlockStrategy == "" {
		input.BlockStrategy = "inherit"
	}
	if err := validateJobSave(input); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	resolvedDeptId, err := resolveJobDeptWriteAccess(ctx, tenantId, input.DeptId)
	if err != nil {
		return 0, err
	}
	input.DeptId = resolvedDeptId
	if input.Id > 0 {
		if _, err := ensureJobAccess(ctx, tenantId, input.Id); err != nil {
			return 0, err
		}
	}
	for _, dependency := range input.Dependencies {
		if dependency.JobId == input.Id && input.Id > 0 {
			return 0, inputError("任务不能依赖自身")
		}
		if _, err := ensureJobAccess(ctx, tenantId, dependency.JobId); err != nil {
			return 0, permissionError("依赖任务不存在或无权访问")
		}
	}
	if input.Id == 0 {
		input.Id = utility.GenID()
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	encryptedHandlerParams, err := jobpayload.EncryptJSONObject(key, tenantId, input.Id, jobpayload.PurposeJobHandlerParams, input.HandlerParams)
	if err != nil {
		return 0, err
	}
	return input.Id, s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var group entity.JobExecutorGroup
		err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Where(do.JobExecutorGroup{Id: input.GroupId, TenantId: tenantId, Status: jobmodel.StatusEnabled}).Where("deleted_at IS NULL").LockUpdate().Scan(&group))
		if err != nil {
			return err
		}
		if group.Id == 0 {
			return businessError("执行器组不存在或已停用")
		}
		if requiresTrustedExecution(input.HandlerType) {
			allowed, err := coreService.Menu().HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
			if err != nil {
				return err
			}
			if err = validateTrustedJobExecution(input.HandlerType, group.TrustedExecution, allowed, true); err != nil {
				return err
			}
		}
		for _, dependency := range input.Dependencies {
			count, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: dependency.JobId, TenantId: tenantId}).Where("deleted_at IS NULL").Count()
			if err != nil || count == 0 {
				if err != nil {
					return err
				}
				return businessError("依赖任务不存在")
			}
			var createsCycle bool
			err = tx.Ctx(txCtx).GetScan(&createsCycle, `WITH RECURSIVE descendants(id) AS (
				SELECT child_job_id FROM job_dependency WHERE tenant_id=$1 AND parent_job_id=$2 AND status='enabled' AND deleted_at IS NULL
				UNION SELECT d.child_job_id FROM job_dependency d JOIN descendants x ON d.parent_job_id=x.id WHERE d.tenant_id=$1 AND d.status='enabled' AND d.deleted_at IS NULL
			) SELECT EXISTS(SELECT 1 FROM descendants WHERE id=$3)`, tenantId, input.Id, dependency.JobId)
			if err != nil {
				return err
			}
			if createsCycle {
				return inputError("任务依赖会形成环")
			}
		}
		var nextTriggerAt *gtime.Time
		if input.Enabled && input.ScheduleType != "none" {
			next, err := NextScheduledAt(ScheduleSpec{Type: input.ScheduleType, CronExpression: input.CronExpression, IntervalSeconds: int64(input.IntervalSeconds), Timezone: input.Timezone}, time.Now())
			if err != nil {
				return err
			}
			nextTriggerAt = gtime.NewFromTime(next)
		}
		data := do.JobDefinition{
			TenantId: tenantId, ExecutorGroupId: input.GroupId, DeptId: input.DeptId, Code: strings.TrimSpace(input.Code), Name: strings.TrimSpace(input.Name), Description: input.Description,
			ScheduleType: input.ScheduleType, CronExpression: strings.TrimSpace(input.CronExpression), Timezone: input.Timezone, IntervalSeconds: input.IntervalSeconds,
			NextTriggerAt: nextTriggerAt, MisfirePolicy: input.MisfirePolicy, HandlerType: input.HandlerType, HandlerName: input.HandlerName,
			HandlerParams: gjson.New(encryptedHandlerParams), RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
			TimeoutSeconds: input.TimeoutSeconds, RetryCount: input.RetryCount, RetryIntervalSeconds: input.RetryIntervalSeconds,
			ShardCount: input.ShardCount, MaxConcurrency: input.MaxConcurrency, ApiTriggerEnabled: input.ApiTriggerEnabled,
			Status: normalizeStatus(input.Enabled), UpdatedBy: userId,
		}
		exists, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: input.Id, TenantId: tenantId}).Count()
		if err != nil {
			return err
		}
		if exists > 0 {
			if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: input.Id, TenantId: tenantId}).Data(data).Update(); err != nil {
				return err
			}
		} else {
			data.Id, data.CreatedBy = input.Id, userId
			if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Data(data).Insert(); err != nil {
				return err
			}
		}
		if _, err = tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Where(do.JobDependency{TenantId: tenantId, ChildJobId: input.Id}).Where("deleted_at IS NULL").Data(do.JobDependency{DeletedAt: gtime.Now(), DeletedBy: userId, UpdatedBy: userId}).Update(); err != nil {
			return err
		}
		for index, dependency := range input.Dependencies {
			if _, err = tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Data(do.JobDependency{
				Id: utility.GenID(), TenantId: tenantId, ParentJobId: dependency.JobId, ChildJobId: input.Id,
				Condition: dependency.Condition, Sort: index, Status: jobmodel.StatusEnabled, CreatedBy: userId, UpdatedBy: userId,
			}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) JobDelete(ctx context.Context, id int64) error {
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	if _, err := ensureJobAccess(ctx, tenantId, id); err != nil {
		return err
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var row struct {
			Id      int64  `json:"id"`
			TokenId string `json:"api_token_id"`
		}
		model := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Fields("id,api_token_id").
			Where(do.JobDefinition{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL")
		model, err := applyJobDataScope(txCtx, model, "")
		if err != nil {
			return err
		}
		if err = optionalScanError(model.LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return permissionError("任务不存在或无权访问")
		}
		active, err := tx.Model(dao.JobExecution.Table()).Ctx(txCtx).Where(do.JobExecution{TenantId: tenantId, JobId: id}).WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Where("deleted_at IS NULL").Count()
		if err != nil {
			return err
		}
		if active > 0 {
			return businessError("任务仍有未结束执行，不能删除")
		}
		if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).Data(do.JobDefinition{Status: jobmodel.StatusDisabled, DeletedAt: gtime.Now(), DeletedBy: userId, UpdatedBy: userId}).Update(); err != nil {
			return err
		}
		if _, err = tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Where("tenant_id=? AND (parent_job_id=? OR child_job_id=?) AND deleted_at IS NULL", tenantId, id, id).Data(do.JobDependency{DeletedAt: gtime.Now(), DeletedBy: userId, UpdatedBy: userId}).Update(); err != nil {
			return err
		}
		if row.TokenId != "" {
			_, err = tx.ExecContext(txCtx, "UPDATE public.job_trigger_identity_locator SET status='revoked',updated_at=NOW() WHERE token_id=$1 AND tenant_id=$2", row.TokenId, tenantId)
		}
		return err
	})
}

func (s *Service) JobStatus(ctx context.Context, id int64, enabled bool) error {
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	if _, err := ensureJobAccess(ctx, tenantId, id); err != nil {
		return err
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var row entity.JobDefinition
		if err := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
			Where(do.JobDefinition{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return permissionError("任务不存在或无权访问")
		}
		if enabled {
			var group entity.JobExecutorGroup
			if err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).
				Where(do.JobExecutorGroup{Id: row.ExecutorGroupId, TenantId: tenantId, Status: jobmodel.StatusEnabled}).
				Where("deleted_at IS NULL").LockUpdate().Scan(&group)); err != nil {
				return err
			}
			if group.Id == 0 {
				return businessError("任务执行器组不存在或未启用")
			}
			allowed := true
			if requiresTrustedExecution(row.HandlerType) {
				var err error
				allowed, err = coreService.Menu().HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
				if err != nil {
					return err
				}
			}
			if err := validateTrustedJobExecution(row.HandlerType, group.TrustedExecution, allowed, true); err != nil {
				return err
			}
		}
		var next *gtime.Time
		if enabled && row.ScheduleType != "none" {
			value, err := NextScheduledAt(ScheduleSpec{Type: row.ScheduleType, CronExpression: row.CronExpression, IntervalSeconds: int64(row.IntervalSeconds), Timezone: row.Timezone}, time.Now())
			if err != nil {
				return err
			}
			next = gtime.NewFromTime(value)
		}
		_, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).
			Data(do.JobDefinition{Status: normalizeStatus(enabled), NextTriggerAt: next, UpdatedBy: userId}).Update()
		return err
	})
}

func (s *Service) JobAPICredential(ctx context.Context, id int64) (*jobmodel.CredentialOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	row, err := ensureJobAccess(ctx, tenantId, id)
	if err != nil {
		return nil, err
	}
	if err = ensureScriptJobPermission(ctx, row.HandlerType); err != nil {
		return nil, err
	}
	if !row.ApiTriggerEnabled {
		return nil, businessError("任务未启用 API 触发")
	}
	credential, err := GenerateCredential(TriggerTokenPrefix)
	if err != nil {
		return nil, err
	}
	output := &jobmodel.CredentialOutput{TokenId: credential.TokenID, Token: credential.Token, CreatedAt: gtime.Now().String()}
	err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var current entity.JobDefinition
		if scanErr := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
			Fields("id,handler_type,api_trigger_enabled,api_token_id").
			Where(do.JobDefinition{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&current)); scanErr != nil {
			return scanErr
		}
		if current.Id == 0 {
			return permissionError("任务不存在或无权访问")
		}
		if err := ensureScriptJobPermission(txCtx, current.HandlerType); err != nil {
			return err
		}
		if !current.ApiTriggerEnabled {
			return businessError("任务未启用 API 触发")
		}
		if current.ApiTokenId != "" {
			if _, err := tx.ExecContext(txCtx, "DELETE FROM public.job_trigger_identity_locator WHERE token_id=$1 AND tenant_id=$2", current.ApiTokenId, tenantId); err != nil {
				return err
			}
		}
		if _, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).Data(do.JobDefinition{ApiTokenId: credential.TokenID, ApiTokenHash: credential.SecretHash, UpdatedBy: userIdFromContext(ctx)}).Update(); err != nil {
			return err
		}
		_, err := tx.ExecContext(txCtx, `INSERT INTO public.job_trigger_identity_locator(token_id,tenant_id,job_id,status) VALUES($1,$2,$3,'active')`, credential.TokenID, tenantId, id)
		return err
	})
	return output, err
}
