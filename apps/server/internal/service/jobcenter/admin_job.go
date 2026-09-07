package jobcenter

import (
	"context"
	"sort"
	"strings"
	"time"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/listfilter"
	coreModel "vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	coreService "vogo/internal/service"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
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
	model := dao.JobDefinition.Ctx(ctx).Where(do.JobDefinition{Id: jobId, TenantId: tenantId})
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
	count, err := dao.AdminDept.Ctx(ctx).Where(do.AdminDept{Id: deptId, TenantId: tenantId}).Count()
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
	model := dao.JobDefinition.Ctx(ctx).As("j").LeftJoin("agent_runtime_environment r", "r.id=j.runtime_environment_id AND r.tenant_id=j.tenant_id AND r.deleted_at IS NULL").
		LeftJoin("admin_role ar", "ar.id=j.api_role_id AND ar.tenant_id=j.tenant_id AND ar.deleted_at IS NULL").Where("j.tenant_id", tenantId).Where("j.deleted_at IS NULL")
	var err error
	model, err = applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where(fieldpolicy.KeywordSQL(ctx, "(j.name ILIKE ? OR j.code ILIKE ?)"), "%"+keyword+"%", "%"+keyword+"%")
	}
	if input.EnvironmentId > 0 {
		model = model.Where("j.runtime_environment_id", input.EnvironmentId)
	}
	if input.Status != "" {
		model = model.Where("j.status", input.Status)
	}
	if input.ScheduleType != "" {
		model = model.Where("j.schedule_type", input.ScheduleType)
	}
	filters, err := listfilter.Prepare(ctx, nil, tenantIdFromContext(ctx), "job", input.Filters, nil)
	if err != nil {
		return nil, err
	}
	model = filters.Apply(model)
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.JobItem, 0)
	err = model.Fields(`j.id,j.runtime_environment_id AS environment_id,COALESCE(r.name,'') AS environment_name,j.code,j.name,j.schedule_type,j.cron_expression,j.timezone,j.interval_seconds,
		j.api_role_id,COALESCE(ar.name,'') AS api_role_name,j.handler_type,j.route_strategy,j.block_strategy,j.api_trigger_enabled,j.status,j.next_trigger_at,j.last_triggered_at,
		j.created_by,j.updated_by,j.created_at,j.updated_at`).
		Order("j.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&items)
	if err == nil {
		err = audituser.Fill(ctx, tenantId, items, func(item *jobmodel.JobItem) *coreModel.AuditInfo {
			return &item.AuditInfo
		})
	}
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
	selector := map[string]string{}
	if row.AgentSelector != nil {
		if err = row.AgentSelector.Scan(&selector); err != nil {
			return nil, err
		}
	}
	output := &jobmodel.JobDetailOutput{JobSaveInput: jobmodel.JobSaveInput{
		Id: row.Id, EnvironmentId: row.RuntimeEnvironmentId, AgentSelector: selector, DeptId: row.DeptId, Code: row.Code, Name: row.Name, Description: row.Description,
		ScheduleType: row.ScheduleType, CronExpression: row.CronExpression, Timezone: row.Timezone, IntervalSeconds: row.IntervalSeconds,
		MisfirePolicy: row.MisfirePolicy, HandlerType: row.HandlerType, HandlerParams: params,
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
	if err = dao.JobDependency.Ctx(ctx).Fields("parent_job_id AS job_id,condition").Where(do.JobDependency{TenantId: row.TenantId, ChildJobId: row.Id, Status: jobmodel.StatusEnabled}).Order("sort ASC,id ASC").Scan(&dependencies); err != nil {
		return nil, err
	}
	for _, dependency := range dependencies {
		output.Dependencies = append(output.Dependencies, jobmodel.JobDependencyInput{JobId: dependency.JobId, Condition: dependency.Condition})
	}
	return output, nil
}

func (s *Service) JobSave(ctx context.Context, input jobmodel.JobSaveInput) (int64, error) {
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
	creating := input.Id == 0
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
		lockIDs := make([]int64, 0, len(input.Dependencies)+1)
		if !creating {
			lockIDs = append(lockIDs, input.Id)
		}
		for _, dependency := range input.Dependencies {
			lockIDs = append(lockIDs, dependency.JobId)
		}
		lockIDs = uniquePositiveIDs(lockIDs)
		sort.Slice(lockIDs, func(i, j int) bool { return lockIDs[i] < lockIDs[j] })
		for _, id := range lockIDs {
			query, err := applyJobDataScope(txCtx, dao.JobDefinition.Ctx(txCtx).TX(tx).Where(do.JobDefinition{TenantId: tenantId, Id: id}), "")
			if err != nil {
				return err
			}
			row, err := query.Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return permissionError("任务或依赖任务不存在、已删除或无权访问")
			}
		}
		configuration, err := loadTaskConfigurationTx(txCtx, tx, tenantId, input.EnvironmentId, true)
		if err != nil {
			return err
		}
		if requiresTrustedExecution(input.HandlerType) {
			allowed, err := coreService.Menu().HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
			if err != nil {
				return err
			}
			if err = validateTrustedJobExecution(input.HandlerType, configuration.TrustedExecution, allowed, true); err != nil {
				return err
			}
		}
		for _, dependency := range input.Dependencies {
			createsCycle, err := tx.Ctx(txCtx).GetValue(`WITH RECURSIVE descendants(id) AS (
				SELECT child_job_id FROM job_dependency WHERE tenant_id=$1 AND parent_job_id=$2 AND status='enabled' AND deleted_at IS NULL
				UNION SELECT d.child_job_id FROM job_dependency d JOIN descendants x ON d.parent_job_id=x.id WHERE d.tenant_id=$1 AND d.status='enabled' AND d.deleted_at IS NULL
			) SELECT EXISTS(SELECT 1 FROM descendants WHERE id=$3)`, tenantId, input.Id, dependency.JobId)
			if err != nil {
				return err
			}
			if createsCycle.Bool() {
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
			TenantId: tenantId, RuntimeEnvironmentId: input.EnvironmentId, AgentSelector: gjson.New(input.AgentSelector), DeptId: input.DeptId, Code: strings.TrimSpace(input.Code), Name: strings.TrimSpace(input.Name), Description: input.Description,
			ScheduleType: input.ScheduleType, CronExpression: strings.TrimSpace(input.CronExpression), Timezone: input.Timezone, IntervalSeconds: input.IntervalSeconds,
			NextTriggerAt: nextTriggerAt, MisfirePolicy: input.MisfirePolicy, HandlerType: input.HandlerType,
			HandlerParams: gjson.New(encryptedHandlerParams), RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
			TimeoutSeconds: input.TimeoutSeconds, RetryCount: input.RetryCount, RetryIntervalSeconds: input.RetryIntervalSeconds,
			ShardCount: input.ShardCount, MaxConcurrency: input.MaxConcurrency, ApiTriggerEnabled: input.ApiTriggerEnabled,
			Status: normalizeStatus(input.Enabled), UpdatedBy: userId,
		}
		if !creating {
			if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: input.Id, TenantId: tenantId}).Data(data).Update(); err != nil {
				return err
			}
		} else {
			data.Id, data.CreatedBy = input.Id, userId
			if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Data(data).Insert(); err != nil {
				return err
			}
		}
		dependencyModel := tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Where(do.JobDependency{TenantId: tenantId, ChildJobId: input.Id})
		if _, err = dependencyModel.Data(do.JobDependency{DeletedBy: userId, UpdatedBy: userId}).Update(); err != nil {
			return err
		}
		if _, err = dependencyModel.Delete(); err != nil {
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

func (s *Service) JobDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	for _, id := range ids {
		if _, err = ensureJobAccess(ctx, tenantId, id); err != nil {
			return err
		}
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var row struct {
				Id      int64  `json:"id"`
				TokenId string `json:"api_token_id"`
			}
			model := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Fields("id,api_token_id").
				Where(do.JobDefinition{Id: id, TenantId: tenantId})
			model, err = applyJobDataScope(txCtx, model, "")
			if err != nil {
				return err
			}
			if err = optionalScanError(model.LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 {
				return permissionError("任务不存在或无权访问")
			}
			active, err := tx.Model(dao.JobExecution.Table()).Ctx(txCtx).Where(do.JobExecution{TenantId: tenantId, JobId: id}).WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Count()
			if err != nil {
				return err
			}
			if active > 0 {
				return businessError("任务仍有未结束执行，不能删除")
			}
			if err = coreService.RestrictDeletedDataChildrenTx(txCtx, tx, "job_definition", id); err != nil {
				return err
			}
			batch := utility.GenID()
			jobModel := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId})
			if _, err = jobModel.Data(do.JobDefinition{Status: jobmodel.StatusDisabled, DeletedBy: userId, UpdatedBy: userId, DeleteBatchId: batch}).Update(); err != nil {
				return err
			}
			if _, err = jobModel.Delete(); err != nil {
				return err
			}
			if err = coreService.SoftDeleteOwnedRelationsTx(txCtx, tx, "job_definition", id, userId, batch); err != nil {
				return err
			}

			if row.TokenId != "" {
				if err = revokeDeletedJobTriggerTx(txCtx, tx, tenantId, id, row.TokenId); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Service) JobStatus(ctx context.Context, ids []int64, enabled bool) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	for _, id := range ids {
		if _, err = ensureJobAccess(ctx, tenantId, id); err != nil {
			return err
		}
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			var row entity.JobDefinition
			if err := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
				Where(do.JobDefinition{Id: id, TenantId: tenantId}).LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 {
				return permissionError("任务不存在或无权访问")
			}
			if enabled {
				configuration, err := loadTaskConfigurationTx(txCtx, tx, tenantId, row.RuntimeEnvironmentId, true)
				if err != nil {
					return err
				}
				allowed := true
				if requiresTrustedExecution(row.HandlerType) {
					var err error
					allowed, err = coreService.Menu().HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
					if err != nil {
						return err
					}
				}
				if err := validateTrustedJobExecution(row.HandlerType, configuration.TrustedExecution, allowed, true); err != nil {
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
			result, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).
				Data(do.JobDefinition{Status: normalizeStatus(enabled), NextTriggerAt: next, UpdatedBy: userId}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return permissionError("任务不存在或无权访问")
			}
		}
		return nil
	})
}

func (s *Service) JobAPICredential(ctx context.Context, id int64, apiRoleID int64) (*jobmodel.CredentialOutput, error) {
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
			Where(do.JobDefinition{Id: id, TenantId: tenantId}).LockUpdate().Scan(&current)); scanErr != nil {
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
		if err := coreService.EnsureOpenAPIRoleBindingTx(txCtx, tx, tenantId, apiRoleID); err != nil {
			return err
		}
		if current.ApiTokenId != "" {
			if _, err := dbmodel.PublicTX(txCtx, tx, dao.JobTriggerIdentityLocator).
				Where(do.JobTriggerIdentityLocator{TokenId: current.ApiTokenId, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		if _, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).Data(do.JobDefinition{ApiTokenId: credential.TokenID, ApiTokenHash: credential.SecretHash, ApiRoleId: apiRoleID, UpdatedBy: userIdFromContext(ctx)}).Update(); err != nil {
			return err
		}
		_, err := dbmodel.PublicTX(txCtx, tx, dao.JobTriggerIdentityLocator).
			Data(do.JobTriggerIdentityLocator{TokenId: credential.TokenID, TenantId: tenantId, JobId: id, Status: "active"}).Insert()
		return err
	})
	return output, err
}
