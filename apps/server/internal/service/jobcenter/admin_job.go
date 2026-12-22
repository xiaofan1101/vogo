package jobcenter

import (
	"context"
	"sort"
	"strings"
	"time"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	coreModel "vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

func applyJobDataScope(ctx context.Context, model *gdb.Model, alias string) (*gdb.Model, error) {
	scope, err := systemaccess.CurrentDataScope(ctx)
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
	condition, args, err := executionSnapshotDataScopeCondition(ctx, alias)
	if err != nil {
		return nil, err
	}
	if condition == "" {
		return model, nil
	}
	return model.Where(condition, args...), nil
}

// executionSnapshotDataScopeCondition 返回当前用户的数据范围在执行表（别名 alias）上的条件，按执行的定义快照判断；
// 全部数据范围时条件为空。
func executionSnapshotDataScopeCondition(ctx context.Context, alias string) (string, []any, error) {
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return "", nil, err
	}
	condition, args := buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, alias, true)
	return condition, args, nil
}

func buildJobDataScopeCondition(scope int, userID, deptID int64, deptTreeIDs []int64, alias string, historical bool) (string, []any) {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	if scope == systemaccess.DataScopeAll {
		return "", nil
	}
	deptExpression := prefix + "dept_id"
	creatorExpression := prefix + "created_by"
	if historical {
		deptExpression = "COALESCE(NULLIF(" + prefix + "definition_snapshot->>'deptId','')::bigint,0)"
		creatorExpression = "COALESCE(NULLIF(" + prefix + "definition_snapshot->>'createdBy','')::bigint," + prefix + "requested_by,0)"
	}
	// 部门 ID 为 0 的任务不属于任何部门，只有全部数据范围的用户可见可改；
	// 其他范围（含本人范围）一律排除，避免未归属任务对所有部门用户敞开。
	assigned := deptExpression + " <> 0"
	if scope == systemaccess.DataScopeSelf {
		extraDepartments := uniquePositiveIDs(deptTreeIDs)
		if len(extraDepartments) == 0 {
			return "(" + assigned + " AND " + creatorExpression + " = ?)", []any{userID}
		}
		return "(" + assigned + " AND (" + creatorExpression + " = ? OR " + deptExpression + " IN(?)))", []any{userID, extraDepartments}
	}
	ids := uniquePositiveIDs(append(append([]int64{}, deptTreeIDs...), deptID))
	if len(ids) == 0 {
		return "1 = 0", nil
	}
	return deptExpression + " IN(?)", []any{ids}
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
		return nil, permissionError("job.job_not_found_or_forbidden")
	}
	return &row, nil
}

// authorizeJobTrigger 是“当前操作人能否触发这个任务”的唯一判断：任务必须在操作人的数据范围内，
// 脚本或命令类任务还要求脚本任务权限。后台手动触发、手动重试以及开放 API 绑定任务
// （公开接口发布、Token 签发与轮换、任务选项）都调用它，不各自拼装检查。
func authorizeJobTrigger(ctx context.Context, tenantId string, jobId int64) (*entity.JobDefinition, error) {
	row, err := ensureJobAccess(ctx, tenantId, jobId)
	if err != nil {
		return nil, err
	}
	if err = ensureScriptJobPermission(ctx, row.HandlerType); err != nil {
		return nil, err
	}
	return row, nil
}

// jobDependencyChild 是依赖边的子任务。Persisted 为 false 表示正在新建、还没有可锁定的行。
type jobDependencyChild struct {
	Id          int64
	HandlerType string
	Persisted   bool
}

// authorizeJobDependenciesTx 是“当前操作人能否让 child 依赖 parentIDs”的唯一检查，保存任务和回收站恢复依赖都调用它：
// 子任务（已存在时）和每个父任务按操作人的数据范围加行锁，范围外或已删除即拒绝；子任务是脚本或命令类时要求脚本任务权限，
// 因为依赖触发子任务时不再复核操作人；任一父任务不能是子任务自身或其后代，否则形成环。
func authorizeJobDependenciesTx(ctx context.Context, tx gdb.TX, tenantID string, child jobDependencyChild, parentIDs []int64) error {
	// 成环检查读的是整个租户的依赖图：只锁新依赖两端的任务挡不住两次并发保存各自加一条边、合起来成环。
	// 依赖图的修改按租户串行，后提交的一方能看到先提交的边。
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":job-dependency-graph"); err != nil {
		return err
	}
	lockIDs := make([]int64, 0, len(parentIDs)+1)
	if child.Persisted {
		lockIDs = append(lockIDs, child.Id)
	}
	for _, parentID := range parentIDs {
		if parentID == child.Id {
			return inputError("job.dependency_self")
		}
		lockIDs = append(lockIDs, parentID)
	}
	lockIDs = uniquePositiveIDs(lockIDs)
	sort.Slice(lockIDs, func(i, j int) bool { return lockIDs[i] < lockIDs[j] })
	for _, id := range lockIDs {
		query, err := applyJobDataScope(ctx, dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: tenantID, Id: id}), "")
		if err != nil {
			return err
		}
		row, err := query.Fields("id").LockUpdate().One()
		if err != nil {
			return err
		}
		if row.IsEmpty() {
			return permissionError("job.dependency_unavailable_or_forbidden")
		}
	}
	if err := ensureScriptJobPermission(ctx, child.HandlerType); err != nil {
		return err
	}
	// 父任务行已加锁，同一父任务的并发新增在这里串行，计数不会被并发绕过。
	for _, parentID := range parentIDs {
		children, err := tx.Model(dao.JobDependency.Table()).Ctx(ctx).
			Where(do.JobDependency{TenantId: tenantID, ParentJobId: parentID}).WhereNot("child_job_id", child.Id).Count()
		if err != nil {
			return err
		}
		if children >= maxJobChildDependencies {
			return inputError("job.child_dependencies_too_many", i18n.Params{"max": maxJobChildDependencies})
		}
	}
	for _, parentID := range parentIDs {
		createsCycle, err := tx.Ctx(ctx).GetValue(`WITH RECURSIVE descendants(id) AS (
			SELECT child_job_id FROM job_dependency WHERE tenant_id=$1 AND parent_job_id=$2 AND status='enabled' AND deleted_at IS NULL
			UNION SELECT d.child_job_id FROM job_dependency d JOIN descendants x ON d.parent_job_id=x.id WHERE d.tenant_id=$1 AND d.status='enabled' AND d.deleted_at IS NULL
		) SELECT EXISTS(SELECT 1 FROM descendants WHERE id=$3)`, tenantID, child.Id, parentID)
		if err != nil {
			return err
		}
		if createsCycle.Bool() {
			return inputError("job.dependency_cycle")
		}
	}
	return nil
}

func ensureScriptJobPermission(ctx context.Context, handlerType string) error {
	if !isScriptHandler(handlerType) {
		return nil
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:job:script"})
	if err != nil {
		return err
	}
	return validateScriptJobPermission(handlerType, allowed)
}

func resolveJobDeptWriteAccess(ctx context.Context, tenantId string, deptId int64) (int64, error) {
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return 0, err
	}
	if scope.Scope != 1 {
		if deptId <= 0 {
			deptId = scope.DeptId
		}
		if deptId <= 0 {
			return 0, permissionError("job.no_owner_department")
		}
		allowed := deptId == scope.DeptId
		for _, id := range scope.DeptTreeIds {
			allowed = allowed || id == deptId
		}
		if !allowed {
			return 0, permissionError("job.department_forbidden")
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
		return 0, inputError("job.department_not_found")
	}
	return deptId, nil
}

func (s *Service) JobList(ctx context.Context, input jobmodel.JobListInput) (*jobmodel.JobListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobDefinition.Ctx(ctx).As("j").LeftJoin("agent_runtime_environment r", "r.id=j.runtime_environment_id AND r.tenant_id=j.tenant_id AND r.deleted_at IS NULL").
		Where("j.tenant_id", tenantId).Where("j.deleted_at IS NULL")
	var err error
	model, err = applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where(fieldpolicy.KeywordSQL(ctx, "(j.name ILIKE ? OR j.code ILIKE ?)"), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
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
	order := listfilter.Order(ctx, "job", "j.", "j.created_at DESC, j.id DESC")
	err = pgmodel.OrderedPage(model, "j.id", order, input.Page, input.PageSize).
		Fields(`j.id,j.runtime_environment_id AS environment_id,COALESCE(r.name,'') AS environment_name,j.code,j.name,j.schedule_type,j.cron_expression,j.timezone,j.interval_seconds,
		j.handler_type,j.route_strategy,j.block_strategy,j.api_trigger_enabled,j.status,j.next_trigger_at,j.last_triggered_at,j.schedule_issue,j.schedule_issue_at,
		j.created_by,j.updated_by,j.created_at,j.updated_at`).
		Scan(&items)
	if err == nil {
		err = audituser.Fill(ctx, tenantId, items, func(item *jobmodel.JobItem) *coreModel.AuditInfo {
			return &item.AuditInfo
		})
	}
	if err == nil && len(items) > 0 {
		err = fillJobExecutionHistory(ctx, tenantId, items)
	}
	return &jobmodel.JobListOutput{Items: items, Total: total}, err
}

// 只查询这一页任务的可见执行快照，任务当前所属部门不能代替历史数据范围。
func fillJobExecutionHistory(ctx context.Context, tenantID string, items []jobmodel.JobItem) error {
	allowed, err := canListExecutions(ctx)
	if err != nil || !allowed {
		for i := range items {
			items[i].ScheduleIssue = ""
			items[i].ScheduleIssueAt = nil
		}
		return err
	}
	byID := make(map[int64]*jobmodel.JobItem, len(items))
	ids := make([]int64, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].Id)
		byID[items[i].Id] = &items[i]
	}
	visible, err := applyExecutionSnapshotDataScope(ctx, dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantID).Where("e.job_id=j.id"), "e")
	if err != nil {
		return err
	}
	// 高频任务在保留期内有几万到几十万条执行：每个任务各沿一个索引只取一条（idx_job_execution_job_created、
	// idx_job_execution_job_succeeded），不把全部执行读出来再挑。
	latest := visible.Clone().Fields("e.status").Order("e.created_at DESC,e.id DESC").Limit(1)
	succeeded := visible.Clone().Where("e.status='succeeded' AND e.finished_at IS NOT NULL").Fields("e.finished_at").Order("e.finished_at DESC").Limit(1)
	var rows []struct {
		JobId         int64
		Status        string
		LastSuccessAt *gtime.Time
	}
	if err = dao.JobDefinition.DB().Model("job_definition j CROSS JOIN LATERAL (?) latest LEFT JOIN LATERAL (?) success ON TRUE", latest, succeeded).
		Ctx(ctx).Unscoped().Where("j.tenant_id", tenantID).WhereIn("j.id", ids).
		Fields("j.id AS job_id,latest.status,success.finished_at AS last_success_at").Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		item := byID[row.JobId]
		item.LastExecutionStatus = row.Status
		item.LastSuccessAt = row.LastSuccessAt
	}
	return nil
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
	stored := map[string]any{}
	if row.HandlerParams != nil {
		stored = row.HandlerParams.Map()
	}
	params, secretNames := splitStoredHandlerParams(row.HandlerType, stored)
	selector := map[string]string{}
	if row.AgentSelector != nil {
		if err = row.AgentSelector.Scan(&selector); err != nil {
			return nil, err
		}
	}
	output := &jobmodel.JobDetailOutput{JobUpdateInput: jobmodel.JobUpdateInput{Id: row.Id, JobCreateInput: jobmodel.JobCreateInput{EnvironmentId: row.RuntimeEnvironmentId, AgentSelector: selector, DeptId: row.DeptId, Code: row.Code, Name: row.Name, Description: row.Description, ScheduleType: row.ScheduleType, CronExpression: row.CronExpression, Timezone: row.Timezone, IntervalSeconds: row.IntervalSeconds, MisfirePolicy: row.MisfirePolicy, HandlerType: row.HandlerType, HandlerParams: params, RouteStrategy: row.RouteStrategy, BlockStrategy: row.BlockStrategy, TimeoutSeconds: row.TimeoutSeconds, RetryCount: row.RetryCount, RetryIntervalSeconds: row.RetryIntervalSeconds, ShardCount: row.ShardCount, MaxConcurrency: row.MaxConcurrency, ApiTriggerEnabled: row.ApiTriggerEnabled, Enabled: row.Status == jobmodel.StatusEnabled}}, SavedSecretParams: secretNames, Status: row.Status, CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt)}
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

// defaultJobTimezone 是没填时区的任务按哪个时区排期：平台设置的系统时区（系统配置 system.timezone），不写死成上海。
func defaultJobTimezone(ctx context.Context) string {
	return strings.TrimSpace(configSvc.RuntimeString(ctx, "system.timezone", "Asia/Shanghai"))
}

func (s *Service) JobCreate(ctx context.Context, input jobmodel.JobCreateInput) (int64, error) {
	if input.HandlerParams == nil {
		input.HandlerParams = map[string]any{}
	}
	if input.Timezone == "" {
		input.Timezone = defaultJobTimezone(ctx)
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
	if err := validateJobInput(input); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)

	resolvedDeptId, err := resolveJobDeptWriteAccess(ctx, tenantId, input.DeptId)
	if err != nil {
		return 0, err
	}
	input.DeptId = resolvedDeptId
	storedSecrets := map[string]string{}
	secretsReusable := true

	for _, dependency := range input.Dependencies {

		if _, err := ensureJobAccess(ctx, tenantId, dependency.JobId); err != nil {
			return 0, permissionError("job.dependency_job_not_found_or_forbidden")
		}
	}

	recordID := snowflake.GenID()

	secrets, err := resolveSecretValues(input.SecretParams, storedSecrets, secretsReusable)
	if err != nil {
		return 0, err
	}
	if err = validateJobConfiguration(ctx, tenantId, input, secrets); err != nil {
		return 0, err
	}
	encryptedSecrets, err := encryptJobSecrets(ctx, tenantId, recordID, secrets)
	if err != nil {
		return 0, err
	}
	handlerParams := storedHandlerParams(input.HandlerType, input.HandlerParams, secretParamNames(input.SecretParams))
	return recordID, s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		parentIDs := make([]int64, 0, len(input.Dependencies))
		for _, dependency := range input.Dependencies {
			parentIDs = append(parentIDs, dependency.JobId)
		}
		if err := authorizeJobDependenciesTx(txCtx, tx, tenantId,
			jobDependencyChild{Id: recordID, HandlerType: input.HandlerType, Persisted: false}, parentIDs); err != nil {
			return err
		}

		// 脚本任务权限已由 authorizeJobDependenciesTx 检查，这里只确认运行环境有启用的 Task Agent 配置。
		if _, err := loadTaskConfigurationTx(txCtx, tx, tenantId, input.EnvironmentId, true); err != nil {
			return err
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
			HandlerParams: gjson.New(handlerParams), SecretParams: gjson.New(encryptedSecrets),
			RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
			TimeoutSeconds: input.TimeoutSeconds, RetryCount: input.RetryCount, RetryIntervalSeconds: input.RetryIntervalSeconds,
			ShardCount: input.ShardCount, MaxConcurrency: input.MaxConcurrency, ApiTriggerEnabled: input.ApiTriggerEnabled,
			Status: normalizeStatus(input.Enabled), UpdatedBy: userId,
		}

		data.Id, data.CreatedBy = recordID, userId
		if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Data(data).Insert(); err != nil {
			return err
		}

		for index, dependency := range input.Dependencies {
			if _, err = tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Data(do.JobDependency{
				Id: snowflake.GenID(), TenantId: tenantId, ParentJobId: dependency.JobId, ChildJobId: recordID,
				Condition: dependency.Condition, Sort: index, Status: jobmodel.StatusEnabled, CreatedBy: userId, UpdatedBy: userId,
			}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) JobUpdate(ctx context.Context, input jobmodel.JobUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if input.HandlerParams == nil {
		input.HandlerParams = map[string]any{}
	}
	if input.Timezone == "" {
		input.Timezone = defaultJobTimezone(ctx)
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
	if err := validateJobInput(input.JobCreateInput); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)

	resolvedDeptId, err := resolveJobDeptWriteAccess(ctx, tenantId, input.DeptId)
	if err != nil {
		return 0, err
	}
	input.DeptId = resolvedDeptId
	var storedSecrets map[string]string
	secretsReusable := true

	existing, err := ensureJobAccess(ctx, tenantId, input.Id)
	if err != nil {
		return 0, err
	}
	if storedSecrets, err = decryptJobSecrets(ctx, tenantId, existing.Id, existing.SecretParams); err != nil {
		return 0, err
	}
	existingParams := map[string]any{}
	if existing.HandlerParams != nil {
		existingParams = existing.HandlerParams.Map()
	}
	existingSelector := map[string]string{}
	if existing.AgentSelector != nil {
		if err = existing.AgentSelector.Scan(&existingSelector); err != nil {
			return 0, err
		}
	}
	secretsReusable = secretDestination(existing.HandlerType, existing.RuntimeEnvironmentId, existingSelector, existingParams) ==
		secretDestination(input.HandlerType, input.EnvironmentId, input.AgentSelector, input.HandlerParams)

	for _, dependency := range input.Dependencies {
		if dependency.JobId == input.Id {
			return 0, inputError("job.dependency_self")
		}
		if _, err := ensureJobAccess(ctx, tenantId, dependency.JobId); err != nil {
			return 0, permissionError("job.dependency_job_not_found_or_forbidden")
		}
	}

	secrets, err := resolveSecretValues(input.SecretParams, storedSecrets, secretsReusable)
	if err != nil {
		return 0, err
	}
	if err = validateJobConfiguration(ctx, tenantId, input.JobCreateInput, secrets); err != nil {
		return 0, err
	}
	encryptedSecrets, err := encryptJobSecrets(ctx, tenantId, input.Id, secrets)
	if err != nil {
		return 0, err
	}
	handlerParams := storedHandlerParams(input.HandlerType, input.HandlerParams, secretParamNames(input.SecretParams))
	return input.Id, s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		parentIDs := make([]int64, 0, len(input.Dependencies))
		for _, dependency := range input.Dependencies {
			parentIDs = append(parentIDs, dependency.JobId)
		}
		if err := authorizeJobDependenciesTx(txCtx, tx, tenantId,
			jobDependencyChild{Id: input.Id, HandlerType: input.HandlerType, Persisted: true}, parentIDs); err != nil {
			return err
		}

		next := jobScheduleState{Active: input.Enabled && input.ScheduleType != "none", Type: input.ScheduleType,
			Cron: strings.TrimSpace(input.CronExpression), Timezone: input.Timezone, Interval: input.IntervalSeconds}
		if err := ensureScheduleChangeAllowedTx(txCtx, tx, tenantId, userId, input.Id, next); err != nil {
			return err
		}

		// 脚本任务权限已由 authorizeJobDependenciesTx 检查，这里只确认运行环境有启用的 Task Agent 配置。
		if _, err := loadTaskConfigurationTx(txCtx, tx, tenantId, input.EnvironmentId, true); err != nil {
			return err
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
			HandlerParams: gjson.New(handlerParams), SecretParams: gjson.New(encryptedSecrets),
			RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
			TimeoutSeconds: input.TimeoutSeconds, RetryCount: input.RetryCount, RetryIntervalSeconds: input.RetryIntervalSeconds,
			ShardCount: input.ShardCount, MaxConcurrency: input.MaxConcurrency, ApiTriggerEnabled: input.ApiTriggerEnabled,
			Status: normalizeStatus(input.Enabled), UpdatedBy: userId,
		}

		if err = clearScheduleIssueTx(txCtx, tx, tenantId, input.Id, nextTriggerAt == nil); err != nil {
			return err
		}
		if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: input.Id, TenantId: tenantId}).Data(data).Update(); err != nil {
			return err
		}

		// 保存时整体替换这个任务的依赖：替换掉的依赖要先确认没有别的数据以强关系引用它们。
		dependencyIDs, err := tx.Model(dao.JobDependency.Table()).Ctx(txCtx).Where(do.JobDependency{TenantId: tenantId, ChildJobId: input.Id}).Fields("id").Array()
		if err != nil {
			return err
		}
		for _, dependencyID := range dependencyIDs {
			if err = relations.RestrictDeletedDataChildrenTx(txCtx, tx, "job_dependency", dependencyID.Int64()); err != nil {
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
				Id: snowflake.GenID(), TenantId: tenantId, ParentJobId: dependency.JobId, ChildJobId: input.Id,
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
				Id int64 `json:"id"`
			}
			model := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Fields("id").
				Where(do.JobDefinition{Id: id, TenantId: tenantId})
			model, err = applyJobDataScope(txCtx, model, "")
			if err != nil {
				return err
			}
			if err = optionalScanError(model.LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.Id == 0 {
				return permissionError("job.job_not_found_or_forbidden")
			}
			active, err := tx.Model(dao.JobExecution.Table()).Ctx(txCtx).Where(do.JobExecution{TenantId: tenantId, JobId: id}).WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Count()
			if err != nil {
				return err
			}
			if active > 0 {
				return businessError("job.job_has_active_executions")
			}
			if err = relations.RestrictDeletedDataChildrenTx(txCtx, tx, "job_definition", id); err != nil {
				return err
			}
			batch := snowflake.GenID()
			jobModel := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId})
			if _, err = jobModel.Data(do.JobDefinition{Status: jobmodel.StatusDisabled, DeletedBy: userId, UpdatedBy: userId, DeleteBatchId: batch}).Update(); err != nil {
				return err
			}
			if _, err = jobModel.Delete(); err != nil {
				return err
			}
			if err = recycleservice.SoftDeleteOwnedRelationsTx(txCtx, tx, tenantId, "job_definition", id, userId, batch); err != nil {
				return err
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
				return permissionError("job.job_not_found_or_forbidden")
			}
			if enabled && row.ScheduleType != "none" && row.Status != jobmodel.StatusEnabled {
				if err := ensureScriptDescendantPermissionTx(txCtx, tx, tenantId, userId, row.Id); err != nil {
					return err
				}
			}
			if enabled {
				if _, err := loadTaskConfigurationTx(txCtx, tx, tenantId, row.RuntimeEnvironmentId, true); err != nil {
					return err
				}
				if isScriptHandler(row.HandlerType) {
					allowed, err := systemaccess.HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
					if err != nil {
						return err
					}
					if err := validateScriptJobPermission(row.HandlerType, allowed); err != nil {
						return err
					}
				}
			}
			var next *gtime.Time
			if enabled && row.ScheduleType != "none" {
				spec := ScheduleSpec{Type: row.ScheduleType, CronExpression: row.CronExpression, IntervalSeconds: int64(row.IntervalSeconds), Timezone: row.Timezone}
				if err := validateScheduleMinInterval(spec); err != nil {
					return err
				}
				value, err := NextScheduledAt(spec, time.Now())
				if err != nil {
					return err
				}
				next = gtime.NewFromTime(value)
			}
			if row.ScheduleIssue != "" || (next == nil && row.NextTriggerAt != nil) {
				if err = clearScheduleIssueTx(txCtx, tx, tenantId, id, next == nil); err != nil {
					return err
				}
			}
			result, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).Where(do.JobDefinition{Id: id, TenantId: tenantId}).
				Data(do.JobDefinition{Status: normalizeStatus(enabled), NextTriggerAt: next, UpdatedBy: userId}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return permissionError("job.job_not_found_or_forbidden")
			}
		}
		return nil
	})
}

// 重设调度时在原行锁内显式清空时间。生成的 DO 会忽略 nil 的时间指针。
func clearScheduleIssueTx(ctx context.Context, tx gdb.TX, tenantID string, jobID int64, unscheduled bool) error {
	model := tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where(do.JobDefinition{Id: jobID, TenantId: tenantID})
	if unscheduled {
		_, err := model.Where("(schedule_issue <> '' OR next_trigger_at IS NOT NULL)").
			Data("schedule_issue", "", "schedule_issue_at", gdb.Raw("NULL"), "next_trigger_at", gdb.Raw("NULL")).Update()
		return err
	}
	_, err := model.Where("schedule_issue <> ''").Data("schedule_issue", "", "schedule_issue_at", gdb.Raw("NULL")).Update()
	return err
}

// jobScheduleState 是任务的调度是否生效及其规则；只有它变化时，保存任务才相当于“设置调度”。
type jobScheduleState struct {
	Active               bool
	Type, Cron, Timezone string
	Interval             int
}

// ensureScheduleChangeAllowedTx 在保存后调度生效、且调度状态或规则与当前不同时，复核脚本后代权限（见 ensureScriptDescendantPermissionTx）。
func ensureScheduleChangeAllowedTx(ctx context.Context, tx gdb.TX, tenantID string, userID, jobID int64, next jobScheduleState) error {
	if !next.Active {
		return nil
	}
	var row entity.JobDefinition
	if err := optionalScanError(tx.Model(dao.JobDefinition.Table()).Ctx(ctx).
		Fields("status,schedule_type,cron_expression,interval_seconds,timezone").
		Where(do.JobDefinition{Id: jobID, TenantId: tenantID}).Scan(&row)); err != nil {
		return err
	}
	current := jobScheduleState{Active: row.Status == jobmodel.StatusEnabled && row.ScheduleType != "none", Type: row.ScheduleType,
		Cron: strings.TrimSpace(row.CronExpression), Timezone: row.Timezone, Interval: row.IntervalSeconds}
	if current == next {
		return nil
	}
	return ensureScriptDescendantPermissionTx(ctx, tx, tenantID, userID, jobID)
}

// ensureScriptDescendantPermissionTx：调度触发会经依赖链带起脚本类后代（见 triggerOriginAllowsScripts），
// 因此给带有启用的脚本类后代的任务设置、修改调度，或启用带调度的这类任务，都要求脚本任务权限。
func ensureScriptDescendantPermissionTx(ctx context.Context, tx gdb.TX, tenantID string, userID, jobID int64) error {
	allowed, err := systemaccess.HasAnyAccessCode(ctx, userID, []string{"job-center:job:script"})
	if err != nil || allowed {
		return err
	}
	hasScriptDescendant, err := tx.Ctx(ctx).GetValue(`WITH RECURSIVE descendants(id) AS (
			SELECT child_job_id FROM job_dependency WHERE tenant_id=? AND parent_job_id=? AND status='enabled' AND deleted_at IS NULL
			UNION SELECT d.child_job_id FROM job_dependency d JOIN descendants x ON d.parent_job_id=x.id
			WHERE d.tenant_id=? AND d.status='enabled' AND d.deleted_at IS NULL
		) SELECT EXISTS(SELECT 1 FROM descendants x JOIN job_definition j ON j.id=x.id AND j.tenant_id=? AND j.deleted_at IS NULL
			WHERE j.status='enabled' AND j.handler_type IN (?))`, tenantID, jobID, tenantID, tenantID, scriptHandlerTypes())
	if err != nil {
		return err
	}
	if hasScriptDescendant.Bool() {
		return permissionError("job.downstream_script_requires_permission")
	}
	return nil
}
