package agentmanager

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
)

func TestDiagnosticRetentionDaysUsesValidatedSettingAndDefault(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings *gjson.Json
		want     int
	}{
		{name: "missing", settings: gjson.New(map[string]any{}), want: 30},
		{name: "configured", settings: gjson.New(map[string]any{"diagnosticRetentionDays": 14}), want: 14},
		{name: "invalid fails safe", settings: gjson.New(map[string]any{"diagnosticRetentionDays": 0}), want: 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := diagnosticRetentionDays(test.settings); got != test.want {
				t.Fatalf("diagnosticRetentionDays()=%d want=%d", got, test.want)
			}
		})
	}
}

func TestDiagnosticCleanupUsesBoundedTenantEnvironmentQuery(t *testing.T) {
	sql := buildDeleteExpiredDiagnosticsSQL()
	for _, expected := range []string{
		"tenant_id=$1", "runtime_environment_id=$2", "collected_at<$3",
		"FOR UPDATE SKIP LOCKED", "LIMIT $4", "DELETE FROM agent_diagnostic_sample",
	} {
		if !strings.Contains(sql, expected) {
			t.Fatalf("diagnostic cleanup SQL missing %q", expected)
		}
	}
}
