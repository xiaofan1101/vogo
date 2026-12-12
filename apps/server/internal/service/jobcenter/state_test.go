package jobcenter

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
)

func TestExecutionStateTransitions(t *testing.T) {
	allowed := [][2]string{
		{"queued", "dispatching"},
		{"dispatching", "running"},
		{"dispatching", "timed_out"},
		{"queued", "running"},
		{"queued", "cancelled"},
		{"running", "succeeded"},
		{"running", "failed"},
		{"running", "timed_out"},
		{"running", "cancelling"},
		{"cancelling", "cancelled"},
		{"failed", "queued"},
		{"timed_out", "queued"},
	}
	for _, pair := range allowed {
		if !CanTransitionExecution(pair[0], pair[1]) {
			t.Fatalf("transition %s -> %s should be allowed", pair[0], pair[1])
		}
	}

	for _, pair := range [][2]string{
		{"succeeded", "running"},
		{"cancelled", "queued"},
		{"failed", "succeeded"},
		{"queued", "succeeded"},
	} {
		if CanTransitionExecution(pair[0], pair[1]) {
			t.Fatalf("transition %s -> %s should be rejected", pair[0], pair[1])
		}
	}
}

func TestProtocolTimeDeviationBoundary(t *testing.T) {
	serverTime := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	if !protocolTimeWithinDeviation(serverTime.Add(5*time.Minute), serverTime, 5*time.Minute) {
		t.Fatal("clock deviation at boundary should be accepted")
	}
	if protocolTimeWithinDeviation(serverTime.Add(5*time.Minute+time.Nanosecond), serverTime, 5*time.Minute) {
		t.Fatal("future Agent time beyond boundary must be rejected")
	}
	if protocolTimeWithinDeviation(serverTime.Add(-5*time.Minute-time.Nanosecond), serverTime, 5*time.Minute) {
		t.Fatal("stale Agent time beyond boundary must be rejected")
	}
}

func TestTimeoutCancellationNormalizesToTimedOutRetry(t *testing.T) {
	status, retryable, errText := normalizeCompletionStatus(
		jobmodel.ExecutionStatusCancelling,
		executionTimeoutError,
		jobmodel.ExecutionStatusCancelled,
		false,
		"",
	)
	if status != jobmodel.ExecutionStatusTimedOut || !retryable || errText != executionTimeoutError {
		t.Fatalf("normalized = (%s,%v,%s)", status, retryable, errText)
	}
	status, retryable, _ = normalizeCompletionStatus(jobmodel.ExecutionStatusCancelling, "user cancelled", jobmodel.ExecutionStatusCancelled, false, "")
	if status != jobmodel.ExecutionStatusCancelled || retryable {
		t.Fatalf("user cancellation must remain cancelled: (%s,%v)", status, retryable)
	}
}

func TestNormalizedTimeoutCompletionRemainsIdempotentOnReplay(t *testing.T) {
	stored := entity.JobExecutionAttempt{Status: jobmodel.ExecutionStatusTimedOut, ErrorMessage: executionTimeoutError}
	if !agentCompletionMatchesTerminal(stored, jobmodel.ExecutionStatusCancelled) {
		t.Fatal("replayed cancellation must match the timed-out result normalized from that request")
	}
	if agentCompletionMatchesTerminal(stored, jobmodel.ExecutionStatusSucceeded) {
		t.Fatal("a genuinely conflicting terminal result must remain rejected")
	}
}

func TestBuildExecutionResultUsesSinglePayloadOrOrderedShardSummary(t *testing.T) {
	exitCode := int64(0)
	single := buildExecutionResult([]executionResultShard{{
		Index: 0, Status: jobmodel.ExecutionStatusSucceeded, ExitCode: &exitCode, HasOutput: true, Output: "ok",
	}})
	_, containsShards := single.Map()["shards"]
	if single.Get("output").String() != "ok" || single.Get("exitCode").Int() != 0 || containsShards {
		t.Fatalf("single-shard result = %s, want the shard payload directly", single.MustToJsonString())
	}

	multiple := buildExecutionResult([]executionResultShard{
		{Index: 2, Status: jobmodel.ExecutionStatusFailed, HasOutput: true, Output: "third"},
		{Index: 0, Status: jobmodel.ExecutionStatusSucceeded, HasOutput: true, Output: "first"},
	})
	if multiple.Get("shards.0.index").Int() != 0 || multiple.Get("shards.0.output").String() != "first" ||
		multiple.Get("shards.1.index").Int() != 2 || multiple.Get("shards.1.status").String() != jobmodel.ExecutionStatusFailed {
		t.Fatalf("multi-shard result is not ordered and minimal: %s", multiple.MustToJsonString())
	}
	if multiple.Get("shards.0").Map()["assignedAgentId"] != nil {
		t.Fatalf("multi-shard result leaked internal routing fields: %s", multiple.MustToJsonString())
	}
}

func TestParentDependencyConditions(t *testing.T) {
	for _, testCase := range []struct {
		condition string
		status    string
		want      bool
	}{
		{"success", jobmodel.ExecutionStatusSucceeded, true},
		{"success", jobmodel.ExecutionStatusFailed, false},
		{"failure", jobmodel.ExecutionStatusFailed, true},
		{"failure", jobmodel.ExecutionStatusTimedOut, true},
		{"failure", jobmodel.ExecutionStatusCancelled, false},
		{"completed", jobmodel.ExecutionStatusCancelled, true},
		{"completed", jobmodel.ExecutionStatusSkipped, true},
	} {
		if got := dependencyMatches(testCase.condition, testCase.status); got != testCase.want {
			t.Fatalf("dependencyMatches(%s,%s)=%v, want %v", testCase.condition, testCase.status, got, testCase.want)
		}
	}
}

func TestAttemptLeaseFencingRejectsStaleWriters(t *testing.T) {
	if !LeaseTokenMatches(42, 42) {
		t.Fatal("current lease token should be accepted")
	}
	if LeaseTokenMatches(43, 42) {
		t.Fatal("stale lease token must be rejected")
	}
}

func TestLogAppendAllowsTerminalSpoolButRejectsExpiredActiveLease(t *testing.T) {
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	future := gtime.New(now.Add(time.Minute))
	past := gtime.New(now.Add(-time.Second))
	finishedWithinGrace := gtime.New(now.Add(-4 * time.Minute))
	finishedAtBoundary := gtime.New(now.Add(-5 * time.Minute))
	finishedExpired := gtime.New(now.Add(-5*time.Minute - time.Nanosecond))
	grace := 5 * time.Minute

	if !canAppendAttemptLog(entity.JobExecutionAttempt{Status: jobmodel.ExecutionStatusRunning, LeaseExpiresAt: future}, now, grace) {
		t.Fatal("active attempt with a current lease must accept logs")
	}
	if canAppendAttemptLog(entity.JobExecutionAttempt{Status: jobmodel.ExecutionStatusRunning, LeaseExpiresAt: past}, now, grace) {
		t.Fatal("active attempt with an expired lease must reject logs")
	}
	for _, status := range []string{
		jobmodel.ExecutionStatusSucceeded,
		jobmodel.ExecutionStatusFailed,
		jobmodel.ExecutionStatusTimedOut,
		jobmodel.ExecutionStatusCancelled,
	} {
		if !canAppendAttemptLog(entity.JobExecutionAttempt{Status: status, FinishedAt: finishedWithinGrace}, now, grace) {
			t.Fatalf("terminal status %s must allow the matching Agent to drain its log spool", status)
		}
		if !canAppendAttemptLog(entity.JobExecutionAttempt{Status: status, FinishedAt: finishedAtBoundary}, now, grace) {
			t.Fatalf("terminal status %s must accept logs at the grace boundary", status)
		}
		if canAppendAttemptLog(entity.JobExecutionAttempt{Status: status, FinishedAt: finishedExpired}, now, grace) {
			t.Fatalf("terminal status %s must reject logs after the grace window", status)
		}
		if canAppendAttemptLog(entity.JobExecutionAttempt{Status: status}, now, grace) {
			t.Fatalf("terminal status %s without a finished time must reject logs", status)
		}
	}
	if canAppendAttemptLog(entity.JobExecutionAttempt{Status: jobmodel.ExecutionStatusSucceeded, FinishedAt: gtime.New(now)}, now, 0) {
		t.Fatal("zero grace must disable terminal log appends")
	}
	if canAppendAttemptLog(entity.JobExecutionAttempt{Status: jobmodel.ExecutionStatusQueued}, now, grace) {
		t.Fatal("unleased queued attempt must reject logs")
	}
}

// 启动命令只从执行快照和当前任务配置的加密参数组出来：脚本名、不加密的参数来自快照，加密参数的值另外合并进去，
// 并带上加密参数名让 Agent 遮挡输出；快照里没有的值取不到时整次执行失败，不会发出缺参数的命令。
func TestAssignmentPayloadMergesSecretsIntoTheSnapshot(t *testing.T) {
	snapshot := map[string]any{"script": "example_echo", "params": map[string]any{"message": "hi"}, "secretParams": []any{"password"}}
	payload, err := assignmentPayload("python", snapshot, map[string]string{"password": "s3cret", "unused": "x"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err = json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	params, _ := got["params"].(map[string]any)
	if got["script"] != "example_echo" || params["message"] != "hi" || params["password"] != "s3cret" || params["unused"] != nil {
		t.Fatalf("unexpected start command: %#v", got)
	}
	if names, _ := got["secretParams"].([]any); len(names) != 1 || names[0] != "password" {
		t.Fatalf("encrypted parameter names were not sent for masking: %#v", got)
	}
	if _, err = assignmentPayload("python", snapshot, map[string]string{}); !errors.Is(err, errSecretParamsUnavailable) {
		t.Fatalf("missing secret must fail the attempt, got %v", err)
	}
	httpPayload, err := assignmentPayload("http", map[string]any{
		"url": "https://example.com", "headers": map[string]any{"Accept": "json"}, "secretHeaders": []any{"Authorization"},
	}, map[string]string{"Authorization": "Bearer t"})
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(httpPayload, &got); err != nil {
		t.Fatal(err)
	}
	headers, _ := got["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer t" || headers["Accept"] != "json" {
		t.Fatalf("encrypted header was not merged: %#v", got)
	}
}

func TestAgentHeartbeatReconcilesDrainState(t *testing.T) {
	tests := []struct {
		name             string
		storedStatus     string
		drainRequested   bool
		reportedDraining bool
		wantStatus       string
	}{
		{name: "normal", storedStatus: "online", wantStatus: "online"},
		{name: "local graceful drain", storedStatus: "online", reportedDraining: true, wantStatus: "draining"},
		{name: "restarted after its own graceful drain", storedStatus: "draining", wantStatus: "online"},
		{name: "admin drain", storedStatus: "draining", drainRequested: true, wantStatus: "draining"},
		{name: "drain acknowledged", storedStatus: "draining", drainRequested: true, reportedDraining: true, wantStatus: "draining"},
		{name: "admin drain after re-enrollment", storedStatus: "offline", drainRequested: true, wantStatus: "draining"},
		{name: "admin resume", storedStatus: "offline", reportedDraining: true, wantStatus: "offline"},
		{name: "resume acknowledged", storedStatus: "offline", wantStatus: "online"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			status := reconcileAgentDrainState(testCase.storedStatus, testCase.drainRequested, testCase.reportedDraining)
			if status != testCase.wantStatus {
				t.Fatalf("reconcileAgentDrainState(%q,%v,%v)=%q, want %q",
					testCase.storedStatus, testCase.drainRequested, testCase.reportedDraining, status, testCase.wantStatus)
			}
		})
	}
}

func TestNoAssignmentOnlyHandlesSQLNoRows(t *testing.T) {
	if !isNoAssignmentError(sql.ErrNoRows) {
		t.Fatal("sql.ErrNoRows must end an empty assignment claim without failing poll")
	}
	if !isNoAssignmentError(fmt.Errorf("claim assignment: %w", sql.ErrNoRows)) {
		t.Fatal("wrapped sql.ErrNoRows must be treated as an empty assignment claim")
	}
	if isNoAssignmentError(errors.New("database unavailable")) {
		t.Fatal("non-empty-result errors must not be swallowed")
	}
}

func TestPollCapabilitiesAreRestrictedToRegisteredCapabilities(t *testing.T) {
	got := intersectCapabilities(
		[]string{"shell", "HTTP", "python", "unknown", "http"},
		[]string{"http", "go"},
	)
	if strings.Join(got, ",") != "http" {
		t.Fatalf("poll advertised unregistered capabilities: %v", got)
	}
}

func TestOptionalScanErrorOnlyNormalizesNoRows(t *testing.T) {
	if err := optionalScanError(sql.ErrNoRows); err != nil {
		t.Fatalf("sql.ErrNoRows was not normalized: %v", err)
	}
	if err := optionalScanError(fmt.Errorf("wrapped: %w", sql.ErrNoRows)); err != nil {
		t.Fatalf("wrapped sql.ErrNoRows was not normalized: %v", err)
	}
	sentinel := errors.New("database failure")
	if err := optionalScanError(sentinel); !errors.Is(err, sentinel) {
		t.Fatalf("database failure was swallowed: %v", err)
	}
}

func TestRetryDecisionIsBoundedAndOnlyForRetryableOutcomes(t *testing.T) {
	cases := []struct {
		attempt, maxRetries int
		status              string
		want                bool
	}{
		{1, 2, "failed", true},
		{2, 2, "timed_out", true},
		{3, 2, "failed", false},
		{1, 2, "cancelled", false},
		{1, 2, "succeeded", false},
	}
	for _, tc := range cases {
		if got := ShouldRetry(tc.attempt, tc.maxRetries, tc.status); got != tc.want {
			t.Fatalf("ShouldRetry(%d,%d,%s)=%v, want %v", tc.attempt, tc.maxRetries, tc.status, got, tc.want)
		}
	}
}

func TestDependentTriggerOnlyIgnoresUnavailableTargets(t *testing.T) {
	for _, err := range []error{errJobUnavailable, errRuntimeEnvironmentUnavailable} {
		if !shouldIgnoreDependentTriggerError(err) {
			t.Fatalf("unavailable dependent target should be skipped: %v", err)
		}
	}
	if shouldIgnoreDependentTriggerError(errors.New("database connection lost")) {
		t.Fatal("real database errors must still roll back terminal finalization")
	}
}

func TestScriptTaskUserActionsRequireHighRiskPermission(t *testing.T) {
	if err := validateScriptJobPermission("http", false); err != nil {
		t.Fatalf("HTTP task action must not require script permission: %v", err)
	}
	for _, handlerType := range []string{"python", "go"} {
		if err := validateScriptJobPermission(handlerType, false); err == nil {
			t.Fatalf("%s task action must require high-risk permission", handlerType)
		}
		if err := validateScriptJobPermission(handlerType, true); err != nil {
			t.Fatalf("script permission should authorize %s task action: %v", handlerType, err)
		}
	}
}

func TestInactiveTenantCannotUsePublicJobCredentials(t *testing.T) {
	if err := validateActiveTenantStatus(1); err != nil {
		t.Fatalf("enabled tenant should be accepted: %v", err)
	}
	for _, status := range []int{0, 2, 3, 4} {
		if err := validateActiveTenantStatus(status); err == nil {
			t.Fatalf("tenant status %d must be rejected for public Agent and Trigger credentials", status)
		}
	}
}

func TestQuarantinedScheduledJobCannotAdvanceNextTrigger(t *testing.T) {
	if shouldAdvanceScheduledJob(true, jobmodel.ScheduleTypeCron, 1) {
		t.Fatal("a quarantined due job must keep next_trigger_at cleared")
	}
	if !shouldAdvanceScheduledJob(false, jobmodel.ScheduleTypeCron, 1) {
		t.Fatal("a healthy cron job must advance its next trigger")
	}
}

func TestBroadcastEligibilityIncludesBusyOnlineAgents(t *testing.T) {
	if !routeAgentEligibleForPlanning("sharding_broadcast", 0) {
		t.Fatal("a busy online Agent must still receive a broadcast shard that waits in its queue")
	}
	if routeAgentEligibleForPlanning("round_robin", 0) {
		t.Fatal("non-broadcast routing must continue to exclude Agents without an available slot")
	}
	if !routeAgentEligibleForPlanning("round_robin", 1) {
		t.Fatal("non-broadcast routing should accept an Agent with capacity")
	}
}

func TestTenantBatchContinuesAndReturnsSanitizedSummary(t *testing.T) {
	visited := make([]string, 0, 3)
	err := runTenantBatch(context.Background(), "scheduler", []string{"tenant_a", "tenant_b", "tenant_c"}, func(tenantID string) error {
		visited = append(visited, tenantID)
		if tenantID == "tenant_a" || tenantID == "tenant_c" {
			return errors.New("password=must-not-leak")
		}
		return nil
	})
	if strings.Join(visited, ",") != "tenant_a,tenant_b,tenant_c" {
		t.Fatalf("tenant batch stopped early: %v", visited)
	}
	if err == nil || !strings.Contains(err.Error(), "tenant_a") || !strings.Contains(err.Error(), "tenant_c") {
		t.Fatalf("tenant failure summary is incomplete: %v", err)
	}
	if strings.Contains(err.Error(), "must-not-leak") {
		t.Fatalf("tenant failure summary leaked the underlying error: %v", err)
	}
}

func TestSelfDataScopeUsesCreatorAndOnlyExplicitExtraDepartments(t *testing.T) {
	condition, args := buildJobDataScopeCondition(systemaccess.DataScopeSelf, 42, 7, nil, "j", false)
	if condition != "(j.dept_id <> 0 AND j.created_by = ?)" || len(args) != 1 || args[0] != int64(42) {
		t.Fatalf("self job condition = %q %#v", condition, args)
	}

	condition, args = buildJobDataScopeCondition(systemaccess.DataScopeSelf, 42, 7, []int64{9, 10}, "j", false)
	if condition != "(j.dept_id <> 0 AND (j.created_by = ? OR j.dept_id IN(?)))" || len(args) != 2 || args[0] != int64(42) {
		t.Fatalf("self job condition with extras = %q %#v", condition, args)
	}
	departments, ok := args[1].([]int64)
	if !ok || len(departments) != 2 || departments[0] != 9 || departments[1] != 10 {
		t.Fatalf("self scope must use only explicitly expanded departments, got %#v", args[1])
	}

	condition, args = buildJobDataScopeCondition(systemaccess.DataScopeSelf, 42, 7, nil, "e", true)
	want := "(COALESCE(NULLIF(e.definition_snapshot->>'deptId','')::bigint,0) <> 0 AND COALESCE(NULLIF(e.definition_snapshot->>'createdBy','')::bigint,e.requested_by,0) = ?)"
	if condition != want || len(args) != 1 || args[0] != int64(42) {
		t.Fatalf("self execution condition = %q %#v", condition, args)
	}
}

// 部门 ID 为 0 的任务只对全部数据范围可见：修复前部门范围条件是 (dept_id = 0 OR dept_id IN(...))，
// 没有部门时退化为 dept_id = 0，任何部门范围用户都能看到并修改未归属部门的任务。
func TestNonAllDataScopesNeverMatchUnassignedDepartment(t *testing.T) {
	for _, scope := range []int{systemaccess.DataScopeDept, systemaccess.DataScopeDeptAndChildren} {
		condition, args := buildJobDataScopeCondition(scope, 42, 7, []int64{9}, "j", false)
		if condition != "j.dept_id IN(?)" || strings.Contains(condition, "= 0") {
			t.Fatalf("scope %d condition = %q %#v, must not include unassigned jobs", scope, condition, args)
		}
		condition, _ = buildJobDataScopeCondition(scope, 42, 0, nil, "j", false)
		if condition != "1 = 0" {
			t.Fatalf("scope %d without departments must match nothing, got %q", scope, condition)
		}
	}
	if condition, _ := buildJobDataScopeCondition(systemaccess.DataScopeAll, 42, 7, nil, "j", false); condition != "" {
		t.Fatalf("all data scope must not filter, got %q", condition)
	}
}

func TestEffectiveAgentAvailableSlotsReservesOutstandingLeases(t *testing.T) {
	tests := []struct {
		name                  string
		total, reported, live int
		want                  int
	}{
		{name: "normal heartbeat", total: 4, reported: 2, live: 2, want: 2},
		{name: "restart cannot forget old leases", total: 4, reported: 4, live: 2, want: 2},
		{name: "all slots reserved", total: 2, reported: 2, live: 3, want: 0},
		{name: "negative report is clamped", total: 2, reported: -1, live: 0, want: 0},
		{name: "report above total is clamped", total: 2, reported: 9, live: 0, want: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := effectiveAgentAvailableSlots(test.total, test.reported, test.live); got != test.want {
				t.Fatalf("effective slots = %d, want %d", got, test.want)
			}
		})
	}
}
