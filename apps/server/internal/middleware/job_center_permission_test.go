package middleware

import (
	"net/http"
	"testing"
)

func TestJobCenterPermissionMatrix(t *testing.T) {
	cases := []struct {
		method string
		path   string
		code   string
	}{
		{http.MethodGet, "/admin/job-center/overview", "job-center:overview:view"},
		{http.MethodGet, "/admin/job-center/executor-groups", "job-center:agent:list"},
		{http.MethodGet, "/admin/job-center/executor-groups/options", "job-center:job:list"},
		{http.MethodPost, "/admin/job-center/executor-groups/save", "job-center:executor-group:manage"},
		{http.MethodGet, "/admin/job-center/agents", "job-center:agent:list"},
		{http.MethodPost, "/admin/job-center/agents/credential", "job-center:agent:credential"},
		{http.MethodPost, "/admin/job-center/agents/delete", "job-center:agent:delete"},
		{http.MethodGet, "/admin/job-center/jobs", "job-center:job:list"},
		{http.MethodGet, "/admin/job-center/jobs/detail", "job-center:job:edit"},
		{http.MethodPost, "/admin/job-center/jobs/trigger", "job-center:job:trigger"},
		{http.MethodGet, "/admin/job-center/executions", "job-center:execution:list"},
		{http.MethodPost, "/admin/job-center/executions/cancel", "job-center:execution:cancel"},
		{http.MethodGet, "/admin/job-center/alert-rules", "job-center:alert:list"},
		{http.MethodPost, "/admin/job-center/alert-rules/save", "job-center:alert:manage"},
		{http.MethodGet, "/admin/job-center/alert-events", "job-center:alert:list"},
		{http.MethodPost, "/admin/job-center/alert-events/retry", "job-center:alert:manage"},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
			if !ok {
				t.Fatalf("permission rule is missing")
			}
			if len(codes) != 1 || codes[0] != tc.code {
				t.Fatalf("unexpected codes: %#v", codes)
			}
		})
	}
}

func TestJobOptionsAllowAnyConsumerListPermission(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/jobs/options", false)
	if !ok {
		t.Fatal("job options permission rule is missing")
	}
	want := []string{"job-center:job:list", "job-center:execution:list", "job-center:alert:list"}
	if len(codes) != len(want) {
		t.Fatalf("job options permissions = %#v", codes)
	}
	for index := range want {
		if codes[index] != want[index] {
			t.Fatalf("job options permissions = %#v", codes)
		}
	}
}

func TestJobCenterIsTenantScopedInsteadOfPlatformOnly(t *testing.T) {
	if isPlatformControlPath("/admin/job-center/jobs") {
		t.Fatal("job center must be available to authorized ordinary tenants")
	}
	if !canAccessPlatformControlPath("tenant_a", "/admin/job-center/jobs") {
		t.Fatal("ordinary tenants must be allowed through the platform path gate")
	}
}
