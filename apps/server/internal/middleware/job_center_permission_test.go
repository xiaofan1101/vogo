package middleware

import (
	"net/http"
	"testing"
)

func TestJobCenterPermissionMatrix(t *testing.T) {
	cases := []struct {
		method string
		path   string
		codes  []string
	}{
		{http.MethodGet, "/admin/job-center/overview", []string{"job-center:overview:view"}},
		{http.MethodGet, "/admin/job-center/agent-configurations", []string{"job-center:configuration:list"}},
		{http.MethodPost, "/admin/job-center/agent-configurations/save", []string{"job-center:configuration:manage"}},
		{http.MethodGet, "/admin/agent-manager/environments", []string{"agent-manager:environment:list"}},
		{http.MethodGet, "/admin/agent-manager/nodes", []string{"agent-manager:node:list", "agent-manager:diagnostic:list"}},
		{http.MethodPost, "/admin/agent-manager/nodes/delete", []string{"agent-manager:node:delete"}},
		{http.MethodGet, "/admin/agent-manager/configurations", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/configurations/package", []string{"agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/nodes/approve", []string{"agent-manager:node:approve"}},
		{http.MethodGet, "/admin/agent-manager/certificate-authorities", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:ca:manage"}},
		{http.MethodGet, "/admin/agent-manager/diagnostics", []string{"agent-manager:diagnostic:list"}},
		{http.MethodGet, "/admin/job-center/jobs", []string{"job-center:job:list"}},
		{http.MethodGet, "/admin/job-center/jobs/detail", []string{"job-center:job:edit"}},
		{http.MethodPost, "/admin/job-center/jobs/trigger", []string{"job-center:job:trigger"}},
		{http.MethodGet, "/admin/job-center/executions", []string{"job-center:execution:list"}},
		{http.MethodGet, "/admin/job-center/executions/shard-attempts", []string{"job-center:execution:list"}},
		{http.MethodPost, "/admin/job-center/executions/cancel", []string{"job-center:execution:cancel"}},
		{http.MethodGet, "/admin/job-center/alert-rules", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-rules/save", []string{"job-center:alert:manage"}},
		{http.MethodGet, "/admin/job-center/alert-events", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-events/retry", []string{"job-center:alert:manage"}},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
			if !ok {
				t.Fatalf("permission rule is missing")
			}
			if len(codes) != len(tc.codes) {
				t.Fatalf("unexpected codes: %#v", codes)
			}
			for index := range tc.codes {
				if codes[index] != tc.codes[index] {
					t.Fatalf("unexpected codes: %#v", codes)
				}
			}
		})
	}
}

func TestStandaloneEnrollmentTicketRouteHasNoPermissionRegistration(t *testing.T) {
	if _, ok := permissionCodesForRoute(http.MethodPost, "/admin/agent-manager/configurations/enrollment-ticket", false); ok {
		t.Fatal("standalone plaintext enrollment-ticket route remains registered")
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

func TestRuntimeEnvironmentOptionsAllowEveryPageConsumer(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/agent-manager/environments/options", false)
	if !ok {
		t.Fatal("runtime environment options permission rule is missing")
	}
	for _, expected := range []string{
		"agent-manager:environment:list", "agent-manager:node:list",
		"agent-manager:configuration:list", "agent-manager:configuration:manage",
		"agent-manager:configuration:package", "agent-manager:ca:manage", "agent-manager:diagnostic:list",
	} {
		found := false
		for _, code := range codes {
			if code == expected {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("runtime environment options permissions missing %q: %#v", expected, codes)
		}
	}
}

func TestTaskEnvironmentOptionsAllowConfigurationAndJobConsumers(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/environments/options", false)
	if !ok {
		t.Fatal("Task environment options permission rule is missing")
	}
	for _, expected := range []string{
		"job-center:configuration:list", "job-center:job:list", "job-center:job:add", "job-center:job:edit",
	} {
		found := false
		for _, code := range codes {
			found = found || code == expected
		}
		if !found {
			t.Fatalf("Task environment options permissions missing %q: %#v", expected, codes)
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
