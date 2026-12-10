package jobcenter

import (
	"strings"
	"testing"
	"time"
)

func TestMaintenanceConfigRejectsUnsafeValues(t *testing.T) {
	valid := defaultMaintenanceRuntimeConfig()
	if err := validateMaintenanceRuntimeConfig(valid); err != nil {
		t.Fatalf("default maintenance config must be valid: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*maintenanceRuntimeConfig)
	}{
		{name: "interval too short", mutate: func(c *maintenanceRuntimeConfig) { c.Interval = 30 * time.Second }},
		{name: "batch disabled", mutate: func(c *maintenanceRuntimeConfig) { c.BatchSize = 0 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := valid
			test.mutate(&config)
			if err := validateMaintenanceRuntimeConfig(config); err == nil {
				t.Fatal("invalid maintenance config was accepted")
			}
		})
	}
}

func TestMaintenanceSQLIsBoundedAndPreservesLiveRecords(t *testing.T) {
	for name, sql := range map[string]string{
		"logs":       buildDeleteExpiredLogsSQL(),
		"alerts":     buildDeleteExpiredAlertEventsSQL(),
		"executions": buildDeleteExpiredExecutionsSQL(),
	} {
		lower := strings.ToLower(sql)
		for _, expected := range []string{"tenant_id=$1", "for update skip locked", "limit $3"} {
			if !strings.Contains(lower, expected) {
				t.Fatalf("%s cleanup is not tenant-scoped and bounded: missing %q", name, expected)
			}
		}
	}
	alerts := strings.ToLower(buildDeleteExpiredAlertEventsSQL())
	for _, expected := range []string{"status='sent'", "status='cancelled'", "retry_count >= $4"} {
		if !strings.Contains(alerts, expected) {
			t.Fatalf("alert cleanup may delete a retryable delivery: missing %q", expected)
		}
	}
	executions := strings.ToLower(buildDeleteExpiredExecutionsSQL())
	for _, expected := range []string{"'succeeded'", "'failed'", "'timed_out'", "'cancelled'", "'skipped'", "not exists", "job_alert_event", "delete from job_log_chunk", "delete from job_execution_attempt", "delete from job_execution_shard"} {
		if !strings.Contains(executions, expected) {
			t.Fatalf("execution cleanup is incomplete or may delete live work: missing %q", expected)
		}
	}
	for _, forbidden := range []string{"'queued'", "'dispatching'", "'running'", "'cancelling'"} {
		if strings.Contains(executions, forbidden) {
			t.Fatalf("execution cleanup includes live status %s", forbidden)
		}
	}
}

// 清理执行记录会连同它的日志一起删：执行记录的保留天数短于日志时按日志的保留天数清理执行记录，日志不会因此提前被删。
func TestExecutionCleanupKeepsLogsForTheirRetention(t *testing.T) {
	for _, tc := range []struct{ logDays, executionDays, want int }{{30, 7, 30}, {30, 90, 90}, {60, 60, 60}} {
		retention := jobRetention{LogDays: tc.logDays, ExecutionDays: tc.executionDays}
		if got := retention.executionCleanupDays(); got != tc.want {
			t.Errorf("logs %d days, executions %d days: executions are cleaned after %d days, want %d", tc.logDays, tc.executionDays, got, tc.want)
		}
	}
}
