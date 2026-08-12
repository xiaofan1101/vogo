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
		{name: "logs retained forever", mutate: func(c *maintenanceRuntimeConfig) { c.LogRetentionDays = 0 }},
		{name: "executions retained forever", mutate: func(c *maintenanceRuntimeConfig) { c.ExecutionRetentionDays = 0 }},
		{name: "alerts retained forever", mutate: func(c *maintenanceRuntimeConfig) { c.AlertRetentionDays = 0 }},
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
