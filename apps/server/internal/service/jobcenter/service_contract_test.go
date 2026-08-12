package jobcenter

import (
	"os"
	"strings"
	"testing"
)

func readJobCenterServiceSource(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTransactionsUseExplicitTX(t *testing.T) {
	service := readJobCenterServiceSource(t, "service.go")
	for _, expected := range []string{
		"fn func(context.Context, gdb.TX) error",
		"g.DB().Ctx(ctx).Transaction(ctx, fn)",
		"return fn(txCtx, tx)",
	} {
		if !strings.Contains(service, expected) {
			t.Fatalf("explicit transaction contract missing %q", expected)
		}
	}
	for _, name := range []string{"admin_executor.go", "admin_job.go", "admin_execution.go", "execution.go", "agent.go", "scheduler.go"} {
		source := readJobCenterServiceSource(t, name)
		if strings.Contains(source, "func(txCtx context.Context) error") {
			t.Fatalf("%s contains a transaction callback without explicit TX", name)
		}
	}
}

func TestExecutionSnapshotExcludesSecretsAndDrivesAssignments(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	agent := readJobCenterServiceSource(t, "agent.go")
	for _, forbidden := range []string{`"apiTokenHash"`, `"apiTokenId"`} {
		if strings.Contains(execution, forbidden) {
			t.Fatalf("definition snapshot leaks credential field %s", forbidden)
		}
	}
	for _, expected := range []string{
		`e.definition_snapshot->>'handlerType'`,
		`row.Definition.Get("handlerParams"`,
		`row.Definition.Get("timeoutSeconds"`,
		`snapshotInt(execution.DefinitionSnapshot, "retryCount"`,
	} {
		if !strings.Contains(agent, expected) {
			t.Fatalf("agent execution is not snapshot-driven: missing %q", expected)
		}
	}
}

func TestBuiltInHandlerNameCannotPretendToSelectCustomRuntime(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_job.go")
	if !strings.Contains(source, "input.HandlerName = strings.TrimSpace(input.HandlerType)") {
		t.Fatal("built-in Agent handlers must derive handlerName from handlerType")
	}
}

func TestTriggerParamsRemainAuditOnly(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	if !strings.Contains(execution, "TriggerParams: gjson.New(encryptedTriggerParams)") ||
		!strings.Contains(execution, "jobpayload.PurposeTriggerParams") {
		t.Fatal("trigger params must remain encrypted at rest for execution audit")
	}
	agent := readJobCenterServiceSource(t, "agent.go")
	if strings.Contains(agent, "e.job_id,e.trigger_params,e.trigger_key") || strings.Contains(agent, "assignmentPayload(handlerParams,") {
		t.Fatal("trigger params must never flow into executable Agent payload")
	}
}

func TestExecutionDataScopeUsesImmutableSnapshot(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_execution.go")
	if strings.Contains(source, `InnerJoin("job_definition j"`) {
		t.Fatal("historical execution access must not depend on current job row")
	}
	helper := readJobCenterServiceSource(t, "admin_job.go")
	if !strings.Contains(helper, `definition_snapshot->>'deptId'`) {
		t.Fatal("historical execution data scope must use snapshot department")
	}
}

func TestSelfScopeGuardsJobAndExecutionEntryPoints(t *testing.T) {
	job := readJobCenterServiceSource(t, "admin_job.go")
	for _, expected := range []string{
		`scope == coreService.DataScopeSelf`,
		`buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, alias, false)`,
		`buildJobDataScopeCondition(scope.Scope, scope.UserId, scope.DeptId, scope.DeptTreeIds, alias, true)`,
		`func (s *Service) JobDetail`,
		`ensureJobAccess(ctx, tenantId, input.Id)`,
	} {
		if !strings.Contains(job, expected) {
			t.Fatalf("self data-scope contract missing %q", expected)
		}
	}
	execution := readJobCenterServiceSource(t, "execution.go")
	if !strings.Contains(execution, `"createdBy": job.CreatedBy`) {
		t.Fatal("execution snapshots must preserve the immutable task creator for historical self scope")
	}
	if !strings.Contains(execution, "ensureJobAccess(ctx, tenantId, input.Id)") {
		t.Fatal("manual trigger must enforce current job self scope")
	}
	retry := readJobCenterServiceSource(t, "admin_execution.go")
	if !strings.Contains(retry, "item, err := s.executionWithAccess(ctx, input.Id)") ||
		!strings.Contains(retry, "ensureJobAccess(ctx, tenantId, item.JobId)") {
		t.Fatal("retry must enforce both historical execution and current job self scope")
	}
}

func TestClaimEnforcesCapacityAndConcurrency(t *testing.T) {
	source := readJobCenterServiceSource(t, "agent.go")
	for _, expected := range []string{
		"limit > agent.AvailableSlots",
		"job-group:%d",
		"max_concurrency FROM job_executor_group",
		`definition_snapshot->>'maxConcurrency'`,
		"available_slots=GREATEST(available_slots-$1,0)",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("atomic claim invariant missing %q", expected)
		}
	}
}

func TestRoundRobinCursorUsesGroupShardProgress(t *testing.T) {
	source := readJobCenterServiceSource(t, "execution.go")
	for _, expected := range []string{
		`Where("e.executor_group_id", job.ExecutorGroupId)`,
		"dispatchCursor = uint64(queuedShardCount)",
		"dispatchCursor+uint64(index)",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("round-robin trigger cursor missing %q", expected)
		}
	}
	if strings.Contains(source, "dispatchCursor += uint64(row.DispatchCount)") {
		t.Fatal("round-robin cursor must not double-count historical dispatch attempts")
	}
}

func TestRoutingAndPreferredFallbackRequireHandlerCapability(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	if !strings.Contains(execution, `a.capabilities @> jsonb_build_array(CAST(? AS text))`) {
		t.Fatal("route candidates must advertise the job handler capability")
	}
	for _, expected := range []string{
		"preferredAgentId := int64(0)",
		"if len(preferredAgents) > 0",
	} {
		if !strings.Contains(execution, expected) {
			t.Fatalf("no matching route candidate must leave preferred agent unset: missing %q", expected)
		}
	}

	agent := readJobCenterServiceSource(t, "agent.go")
	if !strings.Contains(agent, `pa.capabilities @> jsonb_build_array(e.definition_snapshot->>'handlerType')`) {
		t.Fatal("preferred-agent availability must include its current handler capability so capability changes can fall back")
	}
}

func TestAlertRulesHonorAssociatedJobDataScope(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_alert.go")
	for _, expected := range []string{
		`model, err = applyJobDataScope(ctx, model, "j")`,
		"ensureJobAccess(ctx, tenantId, input.JobId)",
		"ensureAlertRuleAccess(ctx, input.Id)",
		"ensureAlertRuleAccess(ctx, id)",
		"requireAllDataScope(ctx)",
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("alert-rule data-scope guard missing %q", expected)
		}
	}
}

func TestJobCenterStartMigratesBeforeScheduler(t *testing.T) {
	source := readJobCenterServiceSource(t, "scheduler.go")
	migration := strings.Index(source, "EnsureJobCenterSchema(ctx)")
	loop := strings.Index(source, "go s.schedulerLoop(ctx)")
	if migration < 0 || loop < 0 || migration > loop {
		t.Fatalf("tenant schema migration must complete before scheduler starts")
	}
	for _, expected := range []string{"loadMaintenanceRuntimeConfig(ctx)", "go s.maintenanceLoop(ctx, maintenanceConfig, alertConfig.MaxAttempts)"} {
		if !strings.Contains(source, expected) {
			t.Fatalf("bounded historical-data maintenance is not started: missing %q", expected)
		}
	}
}

func TestUnavailableDueJobCannotStarveLaterTenantJobs(t *testing.T) {
	source := readJobCenterServiceSource(t, "scheduler.go")
	trigger := strings.Index(source, "s.triggerJobTx(ctx, tx, tenantID, job.Id")
	ignore := strings.Index(source, "shouldSkipScheduledTriggerError(err)")
	clear := strings.Index(source, "next_trigger_at=NULL,status='disabled'")
	if trigger < 0 || ignore < trigger || clear < ignore {
		t.Fatal("scheduler must quarantine unavailable due jobs and continue scanning the tenant batch")
	}
}

func TestRuntimeConfigAndAlertCooldownAreEnforced(t *testing.T) {
	service := readJobCenterServiceSource(t, "service.go")
	for _, key := range []string{"schedulerIntervalMs", "schedulerBatchSize", "leaseSeconds", "heartbeatTimeoutSeconds", "longPollTimeoutSeconds", "misfireGraceMs", "misfireCatchUpLimit", "logChunkMaxBytes", "terminalLogGraceSeconds"} {
		if !strings.Contains(service, key) {
			t.Fatalf("runtime config key is ignored: %s", key)
		}
	}
	maintenance := readJobCenterServiceSource(t, "maintenance.go")
	for _, key := range []string{"intervalMinutes", "batchSize", "logRetentionDays", "executionRetentionDays", "alertRetentionDays"} {
		if !strings.Contains(maintenance, key) {
			t.Fatalf("maintenance runtime config key is ignored: %s", key)
		}
	}
	agent := readJobCenterServiceSource(t, "agent.go")
	for _, expected := range []string{
		"previous.rule_id=$3", "previous.event_type=$6", "previous.channel=$7",
		"previous.payload->>'receiverFingerprint'=$13", "$12*INTERVAL '1 second'",
	} {
		if !strings.Contains(agent, expected) {
			t.Fatalf("alert cooldown SQL missing %q", expected)
		}
	}
	if strings.Contains(agent, "previous.receiver=$8") {
		t.Fatal("alert cooldown must compare the stable receiver fingerprint, not randomized ciphertext")
	}
}

func TestLeaseExpiryAndCancellationFinalizationAreEnforced(t *testing.T) {
	agent := readJobCenterServiceSource(t, "agent.go")
	if strings.Count(agent, "attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now())") < 2 {
		t.Fatal("start and complete must reject expired leases")
	}
	for _, expected := range []string{
		"canAppendAttemptLog(attempt, time.Now().UTC(), time.Duration(s.runtimeConfig().TerminalLogGraceSecond)*time.Second)",
		"AgentId: identity.AgentRecordId, LeaseToken: chunk.LeaseToken",
		"ON CONFLICT (tenant_id,attempt_id,seq)",
	} {
		if !strings.Contains(agent, expected) {
			t.Fatalf("terminal log-spool fencing or idempotency missing %q", expected)
		}
	}
	cancel := readJobCenterServiceSource(t, "admin_execution.go")
	for _, expected := range []string{"NOT EXISTS (SELECT 1 FROM job_execution_attempt", "s.finalizeTerminalExecution("} {
		if !strings.Contains(cancel, expected) {
			t.Fatalf("cancellation finalizer is incomplete: missing %q", expected)
		}
	}
}

func TestBlockStrategiesHaveCompleteTerminalShapes(t *testing.T) {
	source := readJobCenterServiceSource(t, "execution.go")
	for _, expected := range []string{
		`if blockStrategy == "serial"`,
		"job.MaxConcurrency = 1",
		`Where("status", jobmodel.ExecutionStatusQueued)`,
		"covered by a later execution",
		"Status: jobmodel.ExecutionStatusSkipped",
		`s.finalizeTerminalExecution(ctx, tx, tenantId, output.ExecutionId, "blocked by discard_later strategy"`,
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("block strategy invariant missing %q", expected)
		}
	}
}

func TestFixedDelayUsesSharedFirstTerminalFinalizer(t *testing.T) {
	for file, minimumCalls := range map[string]int{
		"agent.go":           1,
		"scheduler.go":       1,
		"admin_execution.go": 1,
		"execution.go":       2,
	} {
		source := readJobCenterServiceSource(t, file)
		if calls := strings.Count(source, "s.finalizeTerminalExecution("); calls < minimumCalls {
			t.Fatalf("%s has %d shared terminal finalizer calls, want at least %d", file, calls, minimumCalls)
		}
	}
	agent := readJobCenterServiceSource(t, "agent.go")
	if strings.Contains(agent, "NextTriggerAt: gtime.New(finishedAt.Add") {
		t.Fatal("Agent completion must not separately advance fixed-delay scheduling")
	}
	scheduler := readJobCenterServiceSource(t, "scheduler.go")
	clearAt := strings.Index(scheduler, "SET next_trigger_at=NULL")
	triggerAt := strings.Index(scheduler, "s.triggerJobTx(")
	if clearAt < 0 || triggerAt < 0 || clearAt > triggerAt {
		t.Fatal("fixed-delay due scan must clear next_trigger_at before a trigger can immediately become skipped")
	}
}

func TestAgentLifecycleMutationsRejectActiveAttempts(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_executor.go")
	if strings.Count(source, "Agent 仍有运行中任务，请先排空") < 2 {
		t.Fatal("credential rotation and disable must reject active Agent attempts")
	}
	if !strings.Contains(source, "执行器组仍有运行中任务，请先排空") {
		t.Fatal("executor group disable must reject active attempts")
	}
}

func TestAgentRegisterAndHeartbeatReserveOutstandingLeaseCapacity(t *testing.T) {
	source := readJobCenterServiceSource(t, "agent.go")
	if calls := strings.Count(source, "countAgentActiveAttempts(txCtx, tx, identity.TenantId, identity.AgentRecordId)"); calls < 2 {
		t.Fatalf("Agent registration and heartbeat must both count outstanding leases, got %d calls", calls)
	}
	if calls := strings.Count(source, "effectiveAgentAvailableSlots("); calls < 3 {
		t.Fatalf("Agent capacity reconciliation is not wired at both lifecycle boundaries, got %d references", calls)
	}
}

func TestExecutionRetryRechecksCurrentJobDataScope(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_execution.go")
	retryStart := strings.Index(source, "func (s *Service) ExecutionRetry")
	if retryStart < 0 {
		t.Fatal("ExecutionRetry implementation is missing")
	}
	retrySource := source[retryStart:]
	accessAt := strings.Index(retrySource, "ensureJobAccess(ctx, tenantId, item.JobId)")
	triggerAt := strings.Index(retrySource, "s.triggerJob(ctx, tenantId, item.JobId")
	if accessAt < 0 || triggerAt < 0 || accessAt > triggerAt {
		t.Fatal("retry must recheck the current job department before creating a new execution")
	}
}

func TestOverviewUsesVisibleJobsAndExecutionSnapshots(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_executor.go")
	for _, expected := range []string{
		`applyJobDataScope(ctx, jobModel, "j")`,
		`applyExecutionSnapshotDataScope(ctx, executionModel, "e")`,
		`WhereIn("executor_group_id", visibleGroupIDs)`,
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("overview data-scope invariant missing %q", expected)
		}
	}
}

func TestExecutorAndAgentAdministrationRequireAllDataScope(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_executor.go")
	for _, name := range []string{
		"ExecutorGroupList", "ExecutorGroupSave", "ExecutorGroupDelete", "ExecutorGroupStatus",
		"AgentList", "AgentCredential", "AgentStatus", "AgentDrain", "AgentDelete",
	} {
		start := strings.Index(source, "func (s *Service) "+name)
		if start < 0 {
			t.Fatalf("%s implementation is missing", name)
		}
		next := strings.Index(source[start+1:], "func (s *Service) ")
		end := len(source)
		if next >= 0 {
			end = start + 1 + next
		}
		if !strings.Contains(source[start:end], "requireAllDataScope(ctx)") {
			t.Fatalf("%s must reject department-scoped administrators", name)
		}
	}
}

func TestJobEditorsUseMinimalEnabledExecutorGroupOptions(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_executor.go")
	start := strings.Index(source, "func (s *Service) ExecutorGroupOptions")
	if start < 0 {
		t.Fatal("executor group option implementation is missing")
	}
	next := strings.Index(source[start+1:], "func (s *Service) ")
	if next < 0 {
		t.Fatal("executor group option implementation boundary is missing")
	}
	section := source[start : start+1+next]
	for _, expected := range []string{`Fields("id,code,name,trusted_execution")`, `Status: jobmodel.StatusEnabled`} {
		if !strings.Contains(section, expected) {
			t.Fatalf("minimal executor group options missing %q", expected)
		}
	}
	if strings.Contains(section, "requireAllDataScope") || strings.Contains(section, "agent_count") {
		t.Fatal("job editor options must not require global data scope or expose Agent administration statistics")
	}
}

func TestCancellingAttemptsCannotRenewLease(t *testing.T) {
	source := readJobCenterServiceSource(t, "agent.go")
	renewStart := strings.Index(source, "func (s *Service) AgentRenew")
	logsStart := strings.Index(source, "func (s *Service) AgentLogs")
	if renewStart < 0 || logsStart <= renewStart {
		t.Fatal("AgentRenew implementation boundaries are missing")
	}
	renewSource := source[renewStart:logsStart]
	if !strings.Contains(renewSource, `Where("status", jobmodel.ExecutionStatusRunning)`) {
		t.Fatal("only running attempts may renew a lease")
	}
	if strings.Contains(renewSource, "ExecutionStatusCancelling") {
		t.Fatal("cancelling attempts must age out instead of renewing indefinitely")
	}
}

func TestTrustedAgentCredentialsRecheckScriptPermission(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_executor.go")
	credentialStart := strings.Index(source, "func (s *Service) AgentCredential")
	statusStart := strings.Index(source, "func (s *Service) AgentStatus")
	if credentialStart < 0 || statusStart <= credentialStart {
		t.Fatal("AgentCredential implementation boundaries are missing")
	}
	credentialSource := source[credentialStart:statusStart]
	for _, expected := range []string{
		`Fields("id,trusted_execution")`,
		`HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})`,
		`validateTrustedAgentCredentialPermission(group.TrustedExecution, allowed)`,
	} {
		if !strings.Contains(credentialSource, expected) {
			t.Fatalf("trusted Agent credential guard missing %q", expected)
		}
	}
}

func TestScriptExecutionTrustBoundaryIsRecheckedAtEveryStateTransition(t *testing.T) {
	job := readJobCenterServiceSource(t, "admin_job.go")
	statusStart := strings.Index(job, "func (s *Service) JobStatus")
	credentialStart := strings.Index(job, "func (s *Service) JobAPICredential")
	if statusStart < 0 || credentialStart <= statusStart {
		t.Fatal("JobStatus implementation boundaries are missing")
	}
	statusSource := job[statusStart:credentialStart]
	for _, expected := range []string{
		`HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})`,
		`validateTrustedJobExecution(row.HandlerType, group.TrustedExecution, allowed, true)`,
	} {
		if !strings.Contains(statusSource, expected) {
			t.Fatalf("script task activation guard missing %q", expected)
		}
	}

	executor := readJobCenterServiceSource(t, "admin_executor.go")
	saveStart := strings.Index(executor, "func (s *Service) ExecutorGroupSave")
	deleteStart := strings.Index(executor, "func (s *Service) ExecutorGroupDelete")
	if saveStart < 0 || deleteStart <= saveStart {
		t.Fatal("ExecutorGroupSave implementation boundaries are missing")
	}
	saveSource := executor[saveStart:deleteStart]
	for _, expected := range []string{"LockUpdate()", "trustedExecutionHandlerTypes()", "受信执行器组仍有关联脚本或命令任务"} {
		if !strings.Contains(saveSource, expected) {
			t.Fatalf("trusted group downgrade guard missing %q", expected)
		}
	}

	execution := readJobCenterServiceSource(t, "execution.go")
	triggerStart := strings.Index(execution, "func (s *Service) triggerJobTx")
	if triggerStart < 0 || !strings.Contains(execution[triggerStart:],
		"validateTrustedJobExecution(job.HandlerType, group.TrustedExecution, true, false)") {
		t.Fatal("runtime trigger must reject script tasks assigned to an untrusted group")
	}
}

func TestScriptPermissionProtectsEveryUserInitiatedExecutionAndSecretRead(t *testing.T) {
	job := readJobCenterServiceSource(t, "admin_job.go")
	for _, name := range []string{"JobDetail", "JobAPICredential"} {
		start := strings.Index(job, "func (s *Service) "+name)
		if start < 0 {
			t.Fatalf("%s implementation is missing", name)
		}
		next := strings.Index(job[start+1:], "func (s *Service) ")
		end := len(job)
		if next >= 0 {
			end = start + 1 + next
		}
		if !strings.Contains(job[start:end], "ensureScriptJobPermission(ctx, row.HandlerType)") {
			t.Fatalf("%s must require script permission for script task secrets/capabilities", name)
		}
	}
	execution := readJobCenterServiceSource(t, "execution.go")
	triggerStart := strings.Index(execution, "func (s *Service) Trigger")
	internalStart := strings.Index(execution, "func (s *Service) triggerJob(")
	if triggerStart < 0 || internalStart <= triggerStart ||
		!strings.Contains(execution[triggerStart:internalStart], "ensureScriptJobPermission(ctx, row.HandlerType)") {
		t.Fatal("manual script trigger must require script permission")
	}
	retry := readJobCenterServiceSource(t, "admin_execution.go")
	retryStart := strings.Index(retry, "func (s *Service) ExecutionRetry")
	if retryStart < 0 || !strings.Contains(retry[retryStart:], "ensureScriptJobPermission(ctx, job.HandlerType)") {
		t.Fatal("manual script retry must require script permission")
	}
	internalTrigger := execution[internalStart:]
	for _, expected := range []string{
		`requireScriptPermission bool`,
		`if requireScriptPermission {`,
		`ensureScriptJobPermission(txCtx, job.HandlerType)`,
	} {
		if !strings.Contains(internalTrigger, expected) {
			t.Fatalf("manual trigger must recheck script permission under the locked job row: missing %q", expected)
		}
	}
	credentialStart := strings.Index(job, "func (s *Service) JobAPICredential")
	if credentialStart < 0 {
		t.Fatal("JobAPICredential implementation is missing")
	}
	credential := job[credentialStart:]
	for _, expected := range []string{
		`LockUpdate().Scan(&current)`,
		`ensureScriptJobPermission(txCtx, current.HandlerType)`,
	} {
		if !strings.Contains(credential, expected) {
			t.Fatalf("API credential rotation must recheck the locked task: missing %q", expected)
		}
	}
}

func TestReadOnlyAlertListCannotRevealReceiverSecrets(t *testing.T) {
	alert := readJobCenterServiceSource(t, "admin_alert.go")
	start := strings.Index(alert, "func (s *Service) AlertRuleList")
	next := strings.Index(alert, "func ensureAlertRuleAccess")
	if start < 0 || next <= start {
		t.Fatal("AlertRuleList implementation boundaries are missing")
	}
	list := alert[start:next]
	for _, expected := range []string{
		`HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:alert:manage"})`,
		`maskAlertReceiver(item.Channels, receiver)`,
	} {
		if !strings.Contains(list, expected) {
			t.Fatalf("read-only alert receiver guard missing %q", expected)
		}
	}
}

func TestBroadcastPlansOneShardForEveryOnlineCapableAgent(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	for _, expected := range []string{
		`if routeAgentEligibleForPlanning(route, row.AvailableSlots)`,
		`if route == "sharding_broadcast"`,
	} {
		if !strings.Contains(execution, expected) {
			t.Fatalf("broadcast planning invariant missing %q", expected)
		}
	}
	if strings.Contains(execution, `Where("a.deleted_at IS NULL AND a.available_slots > 0")`) {
		t.Fatal("the candidate query must not discard busy Agents before choosing the route strategy")
	}
}

func TestResolvedRouteStrategyIsSnapshottedAndDynamicRetriesReplan(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	for _, expected := range []string{
		`definitionSnapshot(key, tenantId, job, effectiveRouteStrategy(job.RouteStrategy, group.RouteStrategy))`,
		`"routeStrategy": effectiveRoute`,
	} {
		if !strings.Contains(execution, expected) {
			t.Fatalf("resolved route snapshot invariant missing %q", expected)
		}
	}
	scheduler := readJobCenterServiceSource(t, "scheduler.go")
	for _, expected := range []string{
		`snapshotString(execution.DefinitionSnapshot, "routeStrategy", "")`,
		`s.selectRetryPreferredAgent(`,
		`PreferredAgentId: retryPreferredAgentID`,
	} {
		if !strings.Contains(scheduler, expected) {
			t.Fatalf("dynamic retry routing invariant missing %q", expected)
		}
	}
	agent := readJobCenterServiceSource(t, "agent.go")
	completeAt := strings.Index(agent, "func (s *Service) completeAgentAttempt")
	aggregateAt := strings.Index(agent, "func aggregateExecution")
	if completeAt < 0 || aggregateAt <= completeAt {
		t.Fatal("Agent completion implementation is missing")
	}
	completion := agent[completeAt:aggregateAt]
	for _, expected := range []string{
		`s.selectRetryPreferredAgent(ctx, tx, identity.TenantId, execution, attempt.AgentId)`,
		`PreferredAgentId: retryPreferredAgentID`,
	} {
		if !strings.Contains(completion, expected) {
			t.Fatalf("Agent-completed dynamic retry routing invariant missing %q", expected)
		}
	}
}

func TestTerminalAggregationPersistsPublicExecutionResult(t *testing.T) {
	agent := readJobCenterServiceSource(t, "agent.go")
	start := strings.Index(agent, "func aggregateExecution")
	if start < 0 {
		t.Fatal("execution aggregation implementation is missing")
	}
	for _, expected := range []string{
		`buildExecutionResult(shards)`,
		`Result: executionResult`,
	} {
		if !strings.Contains(agent[start:], expected) {
			t.Fatalf("terminal execution result aggregation missing %q", expected)
		}
	}
}

func TestAlertRuleCreateKeepsCreateBranchAfterGeneratingID(t *testing.T) {
	source := readJobCenterServiceSource(t, "admin_alert.go")
	start := strings.Index(source, "func (s *Service) AlertRuleSave")
	end := strings.Index(source, "func (s *Service) AlertRuleDelete")
	if start < 0 || end <= start {
		t.Fatal("alert rule save implementation is missing")
	}
	save := source[start:end]
	for _, expected := range []string{
		`creating := input.Id == 0`,
		`if creating {`,
		`if !creating {`,
		`Data(data).Insert()`,
	} {
		if !strings.Contains(save, expected) {
			t.Fatalf("alert rule create/update branching invariant missing %q", expected)
		}
	}
}

func TestDestructiveAdminActionsFenceConcurrentClaimsAndTriggers(t *testing.T) {
	job := readJobCenterServiceSource(t, "admin_job.go")
	jobDeleteStart := strings.Index(job, "func (s *Service) JobDelete")
	jobStatusStart := strings.Index(job, "func (s *Service) JobStatus")
	if jobDeleteStart < 0 || jobStatusStart <= jobDeleteStart {
		t.Fatal("JobDelete implementation boundaries are missing")
	}
	jobDelete := job[jobDeleteStart:jobStatusStart]
	if lockAt, countAt := strings.Index(jobDelete, "LockUpdate().Scan(&row)"), strings.Index(jobDelete, "active, err :="); lockAt < 0 || countAt < 0 || lockAt > countAt {
		t.Fatal("JobDelete must lock the task before checking active executions")
	}

	executor := readJobCenterServiceSource(t, "admin_executor.go")
	groupDeleteStart := strings.Index(executor, "func (s *Service) ExecutorGroupDelete")
	groupStatusStart := strings.Index(executor, "func (s *Service) ExecutorGroupStatus")
	if groupDeleteStart < 0 || groupStatusStart <= groupDeleteStart {
		t.Fatal("ExecutorGroupDelete implementation boundaries are missing")
	}
	groupDelete := executor[groupDeleteStart:groupStatusStart]
	if !strings.Contains(groupDelete, "s.transaction(ctx") || !strings.Contains(groupDelete, "LockUpdate().Scan(&group)") {
		t.Fatal("ExecutorGroupDelete must lock the group in the same transaction as dependency checks")
	}
	agentDeleteStart := strings.Index(executor, "func (s *Service) AgentDelete")
	if agentDeleteStart < 0 {
		t.Fatal("AgentDelete implementation is missing")
	}
	agentDelete := executor[agentDeleteStart:]
	if lockAt, countAt := strings.Index(agentDelete, "LockUpdate().Scan(&row)"), strings.Index(agentDelete, "active, err :="); lockAt < 0 || countAt < 0 || lockAt > countAt {
		t.Fatal("AgentDelete must lock the Agent before checking active attempts")
	}
}

func TestPublicJobCredentialsRequireAnEnabledTenant(t *testing.T) {
	agent := readJobCenterServiceSource(t, "agent.go")
	for _, name := range []string{"AuthenticateAgent", "AuthenticateTrigger"} {
		start := strings.Index(agent, "func (s *Service) "+name)
		if start < 0 {
			t.Fatalf("%s implementation is missing", name)
		}
		next := strings.Index(agent[start+1:], "func (s *Service) ")
		end := len(agent)
		if next >= 0 {
			end = start + 1 + next
		}
		if !strings.Contains(agent[start:end], "ensureActiveTenant(ctx, locator.TenantId)") {
			t.Fatalf("%s must reject credentials belonging to an inactive tenant", name)
		}
	}
	pollStart := strings.Index(agent, "func (s *Service) AgentPoll")
	pollEnd := strings.Index(agent, "func (s *Service) AgentStart")
	if pollStart < 0 || pollEnd <= pollStart || !strings.Contains(agent[pollStart:pollEnd], "ensureActiveTenant(ctx, identity.TenantId)") {
		t.Fatal("long polling must recheck tenant status before every assignment claim")
	}
}

func TestPublicPayloadLimitsHaveAPITagsAndServiceGuards(t *testing.T) {
	agent := readJobCenterServiceSource(t, "agent.go")
	for _, expected := range []string{
		"validateAgentCompletionPayload(input.Output, input.Error)",
		"validateTriggerParams(params)",
	} {
		if !strings.Contains(agent, expected) {
			t.Fatalf("public service payload guard missing %q", expected)
		}
	}
	api := readJobCenterServiceSource(t, "../../../api/api/job/v1/agent.go") + readJobCenterServiceSource(t, "../../../api/api/job/v1/trigger.go")
	for _, expected := range []string{"length:0,1048576", "length:0,65536", "length:0,1024"} {
		if !strings.Contains(api, expected) {
			t.Fatalf("public API validation tag missing %q", expected)
		}
	}
}

func TestAdminTriggerAlsoUsesServicePayloadLimit(t *testing.T) {
	execution := readJobCenterServiceSource(t, "execution.go")
	start := strings.Index(execution, "func (s *Service) Trigger")
	internal := strings.Index(execution, "func (s *Service) triggerJob(")
	if start < 0 || internal <= start || !strings.Contains(execution[start:internal], "validateTriggerParams(input.Params)") {
		t.Fatal("authenticated manual triggers must enforce the same serialized byte limit")
	}
	api := readJobCenterServiceSource(t, "../../../api/admin/jobcenter/job.go")
	if strings.Contains(api, `Params    map[string]any `+"`"+`json:"params" v:"length:`) {
		t.Fatal("manual trigger parameter maps must not use GoFrame string-length validation")
	}
}

func TestAgentLogInsertTreatsSnowflakeShardIDAsBigint(t *testing.T) {
	agent := readJobCenterServiceSource(t, "agent.go")
	if !strings.Contains(agent, "NULLIF($4::bigint,0::bigint)") {
		t.Fatal("Agent log insert must not infer the snowflake shard ID as PostgreSQL integer")
	}
}

func TestExpectedClientFailuresDoNotUseUncodedErrors(t *testing.T) {
	for _, file := range []string{"admin_job.go", "admin_execution.go", "admin_executor.go", "agent.go", "execution.go"} {
		source := readJobCenterServiceSource(t, file)
		if strings.Contains(source, "gerror.New") || strings.Contains(source, "gerror.Wrap") {
			t.Fatalf("%s contains uncoded expected client errors that the response boundary would hide as 500", file)
		}
	}
}

func TestSensitiveJobPayloadsAreEncryptedAtRestAndDecryptedAtBoundaries(t *testing.T) {
	job := readJobCenterServiceSource(t, "admin_job.go")
	for _, expected := range []string{
		`jobpayload.EncryptJSONObject(key, tenantId, input.Id, jobpayload.PurposeJobHandlerParams, input.HandlerParams)`,
		`jobpayload.DecryptJSONObject(key, tenantId, row.Id, jobpayload.PurposeJobHandlerParams, row.HandlerParams.Map())`,
	} {
		if !strings.Contains(job, expected) {
			t.Fatalf("job handler payload encryption boundary missing %q", expected)
		}
	}
	execution := readJobCenterServiceSource(t, "execution.go")
	for _, expected := range []string{
		`jobpayload.PurposeExecutionHandlerParams`,
		`jobpayload.PurposeTriggerParams`,
		`DefinitionSnapshot: gjson.New(snapshot)`,
		`TriggerParams: gjson.New(encryptedTriggerParams)`,
	} {
		if !strings.Contains(execution, expected) {
			t.Fatalf("execution payload encryption boundary missing %q", expected)
		}
	}
	agent := readJobCenterServiceSource(t, "agent.go")
	if !strings.Contains(agent, `jobpayload.DecryptJSONObject(key, identity.TenantId, row.JobId, jobpayload.PurposeExecutionHandlerParams`) {
		t.Fatal("Agent assignment must transparently decrypt the immutable handler payload")
	}
	detail := readJobCenterServiceSource(t, "admin_execution.go")
	if !strings.Contains(detail, `jobpayload.DecryptJSONObject(key, tenantIdFromContext(ctx), item.JobId, jobpayload.PurposeTriggerParams`) {
		t.Fatal("execution detail must transparently decrypt trigger audit params")
	}
	startup := readJobCenterServiceSource(t, "scheduler.go")
	migration := readJobCenterServiceSource(t, "encryption_migration.go")
	if !strings.Contains(startup, "s.backfillEncryptedPayloads(ctx, key)") ||
		!strings.Contains(migration, "func (s *Service) backfillEncryptedPayloads") {
		t.Fatal("startup must backfill legacy plaintext before scheduler loops start")
	}
}

func TestTenantScansContinueAfterIsolatedFailures(t *testing.T) {
	service := readJobCenterServiceSource(t, "service.go")
	if !strings.Contains(service, "runTenantBatch(ctx, \"scheduler\", tenantIds") {
		t.Fatal("scheduler tenant transaction loop must use the continue-on-error batch runner")
	}
	alert := readJobCenterServiceSource(t, "alert_dispatch.go")
	if !strings.Contains(alert, "runTenantBatch(ctx, \"alert\", tenantIDs") {
		t.Fatal("alert tenant loop must use the continue-on-error batch runner")
	}
}
