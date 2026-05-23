package service

import (
	"strings"
	"testing"
)

func TestComputeAgentManagementSQLUpdatesDispatchAndRegisterStatus(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{
			name: "approve",
			sql:  buildComputeAgentApproveSQL(),
			want: []string{"public.sys_compute_agent", "register_status = 'approved'", "dispatch_status = 'enabled'"},
		},
		{
			name: "dispatch",
			sql:  buildComputeAgentDispatchSQL(),
			want: []string{"public.sys_compute_agent", "dispatch_status = $2", "agent_id = $1"},
		},
		{
			name: "reject",
			sql:  buildComputeAgentRejectSQL(),
			want: []string{"public.sys_compute_agent", "register_status = $2", "dispatch_status = 'disabled'"},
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
