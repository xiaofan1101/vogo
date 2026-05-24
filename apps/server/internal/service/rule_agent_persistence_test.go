package service

import (
	"strings"
	"testing"
)

func TestComputeAgentPersistenceSQLUsesPublicTables(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{
			name: "agent",
			sql:  buildComputeAgentUpsertSQL(),
			want: []string{"public.sys_compute_agent", "agent_ip", "ON CONFLICT (agent_id)", "last_seen_at"},
		},
		{
			name: "task",
			sql:  buildComputeAgentTaskStatusUpsertSQL(),
			want: []string{"public.sys_compute_agent_task_status", "ON CONFLICT (tenant_id, agent_id, task_id)", "config_version"},
		},
		{
			name: "field",
			sql:  buildComputeAgentFieldProfileUpsertSQL(),
			want: []string{"public.sys_compute_agent_field_profile", "ON CONFLICT (tenant_id, task_id, field_path)", "sample_values"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, want := range tt.want {
				if !strings.Contains(tt.sql, want) {
					t.Fatalf("SQL should contain %q, got:\n%s", want, tt.sql)
				}
			}
		})
	}
}
