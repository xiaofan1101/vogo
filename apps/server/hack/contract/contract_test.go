package contract

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestGenerateIncludesBoundRoutesAndPermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		payment := findEndpoint(spec.Endpoints, "POST", "/api/v1/payment/callback")
		t.Assert(payment.Request, "CommercePaymentCallbackReq")
		t.Assert(payment.Permission, "public")

		login := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/auth/login")
		t.Assert(login.Request, "LoginReq")
		t.Assert(login.Permission, "public")

		restore := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/platform/backup/restore")
		t.Assert(restore.Request, "TenantBackupRestoreReq")
		t.Assert(restore.Permission, "tenant:backup:restore")

		userInfo := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/user/info")
		t.Assert(userInfo.Request, "GetUserInfoReq")
		t.Assert(userInfo.Permission, "exempt")

		configPublish := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/config-center/releases/publish")
		t.Assert(configPublish.Request, "PublishReq")
		t.Assert(configPublish.Permission, "config-center:release:publish")

		configRead := findEndpoint(spec.Endpoints, "GET", "/api/v1/configs/{appId}/{cluster}/{namespace}")
		t.Assert(configRead.Request, "ConfigReq")
		t.Assert(configRead.Permission, "public")

		rawConfigRead := findEndpoint(spec.Endpoints, "GET", "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}")
		t.Assert(rawConfigRead.Request, "RawConfigReq")
		t.Assert(rawConfigRead.Permission, "public")

		notifications := findEndpoint(spec.Endpoints, "GET", "/api/v1/notifications/v2")
		t.Assert(notifications.Request, "NotificationsReq")
		t.Assert(notifications.Permission, "public")

		for _, endpoint := range spec.Endpoints {
			t.AssertNE(endpoint.Permission, "missing")
		}
	})
}

func TestGenerateIncludesBlankIdentifierControllerMethods(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		cases := []struct {
			method  string
			path    string
			request string
		}{
			{method: "GET", path: "/api/v1/admin/agent-manager/environments/options", request: "RuntimeEnvironmentOptionsReq"},
			{method: "GET", path: "/api/v1/admin/platform/agent-manager/gateway-certificate", request: "PlatformGatewayCertificateStatusReq"},
			{method: "GET", path: "/api/v1/admin/job-center/overview", request: "OverviewReq"},
			{method: "GET", path: "/api/v1/admin/job-center/environments/options", request: "TaskEnvironmentOptionsReq"},
			{method: "GET", path: "/api/v1/admin/job-center/jobs/options", request: "JobOptionsReq"},
		}

		for _, testCase := range cases {
			endpoint := findEndpoint(spec.Endpoints, testCase.method, testCase.path)
			t.Assert(endpoint.Request, testCase.request)
		}
	})
}

func TestAllGeneratedEndpointsUseV1Namespace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		for _, endpoint := range spec.Endpoints {
			t.Assert(strings.HasPrefix(endpoint.Path, "/api/v1/"), true)
		}
	})
}

func TestRenderOpenAPIContainsGeneratedPaths(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		raw, err := RenderOpenAPI(spec)
		t.AssertNil(err)
		text := string(raw)
		t.AssertNE(text, "")
		t.Assert(stringsContains(text, `"/api/v1/admin/platform/backup/restore"`), true)
		t.Assert(stringsContains(text, `"x-permission": "tenant:backup:restore"`), true)
		t.Assert(stringsContains(text, `"/api/v1/payment/callback"`), true)
		t.Assert(stringsContains(text, `"/api/v1/configs/{appId}/{cluster}/{namespace}"`), true)
		t.Assert(stringsContains(text, `"/api/v1/notifications/v2"`), true)
	})
}

func TestGeneratedFilesAreCurrent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := projectRoot(t)
		spec, err := Generate(root)
		t.AssertNil(err)

		expectedOpenAPI, err := RenderOpenAPI(spec)
		t.AssertNil(err)
		expectedOpenAPI = append(expectedOpenAPI, '\n')

		generatedDir := filepath.Join(root, "..", "..", "docs", "generated")
		actualContract, err := os.ReadFile(filepath.Join(generatedDir, "admin-api-contract.md"))
		t.AssertNil(err)
		actualOpenAPI, err := os.ReadFile(filepath.Join(generatedDir, "admin-openapi.json"))
		t.AssertNil(err)

		t.Assert(string(actualContract), string(RenderMarkdown(spec)))
		t.Assert(string(actualOpenAPI), string(expectedOpenAPI))
	})
}

func projectRoot(t *gtest.T) string {
	_, file, _, ok := runtime.Caller(0)
	t.Assert(ok, true)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func findEndpoint(endpoints []Endpoint, method, path string) Endpoint {
	for _, endpoint := range endpoints {
		if endpoint.Method == method && endpoint.Path == path {
			return endpoint
		}
	}
	return Endpoint{}
}

func stringsContains(text, needle string) bool {
	return strings.Contains(text, needle)
}
