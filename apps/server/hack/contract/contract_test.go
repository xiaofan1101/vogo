package contract

import (
	"encoding/json"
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

		userUnlock := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/user/unlock")
		t.Assert(userUnlock.Request, "UserUnlockReq")
		t.Assert(userUnlock.Response, "UserUnlockRes")
		t.Assert(userUnlock.Permission, "system:user:unlock")
		userLock := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/user/lock")
		t.Assert(userLock.Request, "UserLockReq")
		t.Assert(userLock.Response, "UserLockRes")
		t.Assert(userLock.Permission, "system:user:lock")
		t.Assert(findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/account-lock/unlock").Path, "")
		t.Assert(findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/account-lock/list").Path, "")

		configPublish := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/config-center/releases/publish")
		t.Assert(configPublish.Request, "PublishReq")
		t.Assert(configPublish.Permission, "config-center:release:publish")

		configRead := findEndpoint(spec.Endpoints, "GET", "/api/v1/configs/{appId}/{cluster}/{namespace}")
		t.Assert(configRead.Request, "ConfigReq")
		t.Assert(configRead.Permission, "public")

		rawConfigRead := findEndpoint(spec.Endpoints, "GET", "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}")
		t.Assert(rawConfigRead.Request, "RawConfigReq")
		t.Assert(rawConfigRead.Permission, "public")

		// 身份源列表上的启停开关调用这个接口，接口定义、权限规则与路由注册要一致。
		identityStatus := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/identity-source/status")
		t.Assert(identityStatus.Request, "IdentityStatusReq")
		t.Assert(identityStatus.Permission, "system:identity-source:manage")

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

func TestGenerateIncludesControllerResponseTypes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		cases := []struct {
			method   string
			path     string
			response string
		}{
			{method: "POST", path: "/api/v1/admin/auth/login", response: "LoginRes"},
			{method: "GET", path: "/api/v1/configs/{appId}/{cluster}/{namespace}", response: "ConfigRes"},
			{method: "GET", path: "/api/v1/notifications/v2", response: "NotificationsRes"},
			{method: "POST", path: "/api/v1/payment/alipay/callback", response: "CommercePaymentCallbackRes"},
		}

		for _, testCase := range cases {
			endpoint := findEndpoint(spec.Endpoints, testCase.method, testCase.path)
			t.Assert(endpoint.Response, testCase.response)
		}
	})
}

func TestGenerateAssignsUniqueOperationIDs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		seen := make(map[string]string, len(spec.Endpoints))
		routes := make(map[string]struct{}, len(spec.Endpoints))
		for _, endpoint := range spec.Endpoints {
			key := endpoint.Method + " " + endpoint.Path
			if _, ok := routes[key]; ok {
				t.Fatalf("route %s was exported more than once", key)
			}
			routes[key] = struct{}{}
			if previous := seen[endpoint.OperationId]; previous != "" {
				t.Fatalf("operationId %q is shared by %s and %s", endpoint.OperationId, previous, key)
			}
			seen[endpoint.OperationId] = key
		}

		login := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/auth/login")
		t.Assert(login.OperationId, "Login")
		platformTenantList := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/platform/tenant/list")
		t.Assert(platformTenantList.OperationId, "TenantList")
		t.Assert(findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/tenant/list").Path, "")
	})
}

// 契约导出路由源码里的每个 group.Bind，以及代码生成的模块在控制器里登记的每个处理方法。
func TestGenerateExportsEveryControllerBinding(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := projectRoot(t)
		bindings, generatedPrefix, err := scanRouteSource(filepath.Join(root, "internal", "router"))
		t.AssertNil(err)
		modules, err := readGeneratedModules(filepath.Join(root, "internal", "controller", "admin"))
		t.AssertNil(err)
		generated, err := generatedRouteBindings(modules, generatedPrefix)
		t.AssertNil(err)
		spec, err := Generate(root)
		t.AssertNil(err)
		t.Assert(len(spec.Endpoints), len(bindings)+len(generated))
	})
}

func TestGeneratePathParametersMatchRequestFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)
		for _, endpoint := range spec.Endpoints {
			placeholders := make(map[string]struct{})
			for _, match := range pathParamPattern.FindAllStringSubmatch(endpoint.Path, -1) {
				placeholders[match[1]] = struct{}{}
			}
			pathFields := make(map[string]struct{})
			for _, field := range endpoint.requestFields {
				if field.In == "path" {
					pathFields[field.Name] = struct{}{}
				}
			}
			for name := range placeholders {
				if _, ok := pathFields[name]; !ok {
					t.Fatalf("%s %s path parameter %q has no matching in:path request field", endpoint.Method, endpoint.Path, name)
				}
			}
			for name := range pathFields {
				if _, ok := placeholders[name]; !ok {
					t.Fatalf("%s %s request field %q is marked in:path but is absent from the path", endpoint.Method, endpoint.Path, name)
				}
			}
		}
	})
}

func TestAllGeneratedEndpointsUseV1Namespace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		for _, endpoint := range spec.Endpoints {
			t.Assert(strings.HasPrefix(endpoint.Path, "/api/v1/"), true)
			if endpoint.Path != "/api/v1/notifications/v2" {
				t.Assert(strings.Contains(strings.TrimPrefix(endpoint.Path, "/api/v1/"), "/v1/"), false)
				t.Assert(strings.Contains(strings.TrimPrefix(endpoint.Path, "/api/v1/"), "/v2"), false)
			}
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

func TestRenderOpenAPIIncludesSecurityAndResponseContracts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		raw, err := RenderOpenAPI(spec)
		t.AssertNil(err)
		text := string(raw)
		t.Assert(stringsContains(text, `"bearerAuth"`), true)
		t.Assert(stringsContains(text, `"type": "http"`), true)
		t.Assert(stringsContains(text, `"scheme": "bearer"`), true)
		t.Assert(stringsContains(text, `"SuccessResponse"`), true)
		t.Assert(stringsContains(text, `"ErrorResponse"`), true)
		t.Assert(stringsContains(text, `"x-request-type": "LoginReq"`), true)
		t.Assert(stringsContains(text, `"$ref": "#/components/schemas/SuccessResponse"`), true)
		t.Assert(stringsContains(text, `"$ref": "#/components/schemas/ErrorResponse"`), true)

		loginStart := strings.Index(text, `"/api/v1/admin/auth/login"`)
		if loginStart < 0 {
			t.Fatal("login endpoint is missing")
		}
		loginEnd := strings.Index(text[loginStart+1:], "\n    \"/api/v1/")
		if loginEnd < 0 {
			loginEnd = len(text) - loginStart - 1
		}
		login := text[loginStart : loginStart+1+loginEnd]
		t.Assert(stringsContains(login, `"security"`), false)

		userStart := strings.Index(text, `"/api/v1/admin/user/info"`)
		if userStart < 0 {
			t.Fatal("user info endpoint is missing")
		}
		userEnd := strings.Index(text[userStart+1:], "\n    \"/api/v1/")
		if userEnd < 0 {
			userEnd = len(text) - userStart - 1
		}
		userInfo := text[userStart : userStart+1+userEnd]
		t.Assert(stringsContains(userInfo, `"security"`), true)

		for _, route := range []string{
			`"/api/v1/configs/{appId}/{cluster}/{namespace}"`,
			`"/api/v1/job/trigger"`,
			`"/api/v1/member/profile"`,
		} {
			start := strings.Index(text, route)
			if start < 0 {
				t.Fatalf("authenticated public endpoint %s is missing", route)
			}
			end := strings.Index(text[start+1:], "\n    \"/api/v1/")
			if end < 0 {
				end = len(text) - start - 1
			}
			t.Assert(stringsContains(text[start:start+1+end], `"security"`), true)
		}
	})
}

func TestRenderOpenAPIDeclaresPathParameters(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		raw, err := RenderOpenAPI(Spec{Endpoints: []Endpoint{{
			Method:      "GET",
			Path:        "/api/v1/configs/{appId}/{namespace}",
			Request:     "ConfigReq",
			Summary:     "read config",
			Tag:         "Config",
			OperationId: "Config",
			Permission:  "public",
		}}})
		t.AssertNil(err)
		text := string(raw)
		for _, name := range []string{"appId", "namespace"} {
			t.Assert(stringsContains(text, `"name": "`+name+`"`), true)
		}
		t.Assert(stringsContains(text, `"in": "path"`), true)
		t.Assert(stringsContains(text, `"required": true`), true)
	})
}

func TestRenderOpenAPIGeneratesFieldLevelSchemasAndParameters(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)
		schemas := nestedMap(t, doc, "components", "schemas")

		loginReq := nestedMap(t, schemas, "admin.common.LoginReq")
		loginProperties := nestedMap(t, loginReq, "properties")
		t.Assert(nestedMap(t, loginProperties, "username")["type"], "string")
		t.Assert(nestedMap(t, loginProperties, "tenantId")["default"], "default")
		t.Assert(stringSlice(loginReq["required"]), []string{"password", "username"})

		loginRes := nestedMap(t, schemas, "admin.common.LoginRes")
		loginResProperties := nestedMap(t, loginRes, "properties")
		t.Assert(nestedMap(t, loginResProperties, "userId")["type"], "string")
		t.Assert(loginResProperties["sessionId"], nil)

		jobListReq := nestedMap(t, schemas, "admin.jobcenter.JobListReq")
		jobProperties := nestedMap(t, jobListReq, "properties")
		t.Assert(nestedMap(t, jobProperties, "page")["default"], float64(1))
		t.Assert(nestedMap(t, jobProperties, "pageSize")["maximum"], float64(200))

		userEditReq := nestedMap(t, schemas, "admin.system.UserEditReq")
		validFrom := nestedMap(t, nestedMap(t, userEditReq, "properties"), "validFrom")
		t.Assert(validFrom["type"], "string")
		t.Assert(validFrom["format"], "date-time")
		t.Assert(validFrom["nullable"], true)

		diagnosticItem := nestedMap(t, schemas, "admin.agentmanager.DiagnosticItem")
		memoryBytes := nestedMap(t, nestedMap(t, diagnosticItem, "properties"), "memoryBytes")
		t.Assert(memoryBytes["type"], "string")
		t.Assert(memoryBytes["nullable"], true)

		loginOperation := operation(t, doc, "POST", "/api/v1/admin/auth/login")
		loginBodySchema := nestedMap(t, loginOperation, "requestBody", "content", "application/json", "schema")
		t.Assert(loginBodySchema["$ref"], "#/components/schemas/admin.common.LoginReq")
		t.Assert(nestedMap(t, loginOperation, "requestBody")["required"], true)
		loginData := nestedMap(t, loginOperation, "responses", "200", "content", "application/json", "schema", "allOf", "properties", "data")
		t.Assert(loginData["$ref"], "#/components/schemas/admin.common.LoginRes")

		configOperation := operation(t, doc, "GET", "/api/v1/configs/{appId}/{cluster}/{namespace}")
		parameters := configOperation["parameters"].([]interface{})
		t.Assert(len(parameters), 6)
		t.Assert(parameter(t, parameters, "appId")["in"], "path")
		t.Assert(parameter(t, parameters, "appId")["required"], true)
		t.Assert(parameter(t, parameters, "releaseKey")["in"], "query")

		diagnosticOperation := operation(t, doc, "GET", "/api/v1/admin/agent-manager/diagnostics")
		diagnosticParameters := diagnosticOperation["parameters"].([]interface{})
		diagnosticEnvironment := parameter(t, diagnosticParameters, "environmentId")
		t.Assert(nestedMap(t, diagnosticEnvironment, "schema")["type"], "string")

		uploadOperation := operation(t, doc, "POST", "/api/v1/admin/attachment/upload")
		uploadSchema := nestedMap(t, uploadOperation, "requestBody", "content", "multipart/form-data", "schema")
		t.Assert(uploadSchema["$ref"], "#/components/schemas/admin.common.AttachmentUploadReq")
		t.Assert(nestedMap(t, uploadOperation, "requestBody")["required"], true)
		uploadFile := nestedMap(t, nestedMap(t, schemas, "admin.common.AttachmentUploadReq"), "properties", "file")
		t.Assert(uploadFile["type"], "string")
		t.Assert(uploadFile["format"], "binary")

		attachmentItems := nestedMap(t, nestedMap(t, schemas, "admin.common.AttachmentListRes"), "properties", "items")
		t.Assert(attachmentItems["type"], "array")
		t.Assert(nestedMap(t, attachmentItems, "items")["$ref"], "#/components/schemas/admin.common.AttachmentItem")

		jobDetail := nestedMap(t, schemas, "admin.jobcenter.JobDetailRes")
		jobDetailProperties := nestedMap(t, jobDetail, "properties")
		t.Assert(nestedMap(t, nestedMap(t, jobDetailProperties, "agentSelector"), "additionalProperties")["type"], "string")
		handlerParams := nestedMap(t, jobDetailProperties, "handlerParams")
		t.Assert(handlerParams["additionalProperties"], true)
	})
}

func TestRenderOpenAPIAllowsArbitraryJSONValuesInAnyMaps(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)
		schemas := nestedMap(t, doc, "components", "schemas")
		triggerParams := nestedMap(t, schemas, "api.job.v1.TriggerReq", "properties", "params")

		t.Assert(triggerParams["type"], "object")
		t.Assert(triggerParams["additionalProperties"], true)
	})
}

func TestRenderOpenAPIDocumentsLogoutAsOptionalBearer(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)
		logout := operation(t, doc, "POST", "/api/v1/admin/auth/logout")
		security := logout["security"].([]interface{})
		t.Assert(len(security), 2)
		t.Assert(len(security[0].(map[string]interface{})), 0)
		t.Assert(security[1].(map[string]interface{})["bearerAuth"] != nil, true)
		t.Assert(strings.Contains(logout["description"].(string), "幂等"), true)

		responses := nestedMap(t, logout, "responses")
		t.Assert(responses["401"], nil)
		t.Assert(responses["403"], nil)
	})
}

func TestRenderOpenAPIHasNoDanglingComponentReferences(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)
		schemas := nestedMap(t, doc, "components", "schemas")
		walkJSON(doc, func(value string) {
			const prefix = "#/components/schemas/"
			if strings.HasPrefix(value, prefix) {
				t.Assert(schemas[strings.TrimPrefix(value, prefix)] != nil, true)
			}
		})
	})
}

func TestRenderOpenAPIDeclaresDirectResponseModes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)

		assertRawResponseContentType(t, doc, "POST", "/api/v1/admin/agent-manager/configurations/package", "application/octet-stream")
		assertRawResponseContentType(t, doc, "GET", "/api/v1/attachment/download", "application/octet-stream")
		assertRawResponseContentType(t, doc, "GET", "/api/v1/admin/platform/backup/download", "application/octet-stream")
		assertRawResponseContentType(t, doc, "GET", "/api/v1/admin/job-center/executions/logs/stream", "text/event-stream")
		assertRawResponseContentType(t, doc, "GET", "/api/v1/admin/notice/inbox/stream", "text/event-stream")
		assertRawResponseContentType(t, doc, "POST", "/api/v1/payment/alipay/callback", "text/plain")
		assertRawResponseContentType(t, doc, "POST", "/api/v1/payment/wechat-pay/callback", "application/json")

		downloadResponses := nestedMap(t, operation(t, doc, "GET", "/api/v1/admin/platform/backup/download"), "responses")
		t.Assert(downloadResponses["302"] != nil, true)

		configResponses := nestedMap(t, operation(t, doc, "GET", "/api/v1/configs/{appId}/{cluster}/{namespace}"), "responses")
		t.Assert(configResponses["304"] != nil, true)
		configSchema := nestedMap(t, configResponses, "200", "content", "application/json", "schema")
		t.Assert(configSchema["$ref"], "#/components/schemas/api.config.v1.ConfigRes")

		rawConfigResponses := nestedMap(t, operation(t, doc, "GET", "/api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}"), "responses")
		rawConfigContent := nestedMap(t, rawConfigResponses, "200", "content")
		for _, contentType := range []string{"application/json", "application/yaml", "text/plain"} {
			t.Assert(rawConfigContent[contentType] != nil, true)
		}
		t.Assert(rawConfigContent["application/xml"], nil)
		jsonConfigSchema := nestedMap(t, rawConfigContent, "application/json", "schema")
		t.Assert(jsonConfigSchema["type"], nil)
		t.Assert(rawConfigResponses["304"] != nil, true)

		notificationResponses := nestedMap(t, operation(t, doc, "GET", "/api/v1/notifications/v2"), "responses")
		notificationSchema := nestedMap(t, notificationResponses, "200", "content", "application/json", "schema")
		t.Assert(notificationSchema["$ref"], "#/components/schemas/api.config.v1.NotificationsRes")
		t.Assert(notificationResponses["304"] != nil, true)
	})
}

func TestRenderOpenAPIDeclaresRawCallbackRequests(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)

		alipay := operation(t, doc, "POST", "/api/v1/payment/alipay/callback")
		alipayBody := nestedMap(t, alipay, "requestBody")
		t.Assert(alipayBody["required"], true)
		alipaySchema := nestedMap(t, alipayBody, "content", "application/x-www-form-urlencoded", "schema")
		t.Assert(alipaySchema["type"], "object")
		t.Assert(nestedMap(t, alipaySchema, "additionalProperties")["type"], "string")

		wechat := operation(t, doc, "POST", "/api/v1/payment/wechat-pay/callback")
		wechatBody := nestedMap(t, wechat, "requestBody")
		t.Assert(wechatBody["required"], true)
		wechatSchema := nestedMap(t, wechatBody, "content", "application/json", "schema")
		t.Assert(wechatSchema["type"], "object")
		t.Assert(wechatSchema["additionalProperties"], true)
		parameters := wechat["parameters"].([]interface{})
		for _, name := range []string{"Wechatpay-Timestamp", "Wechatpay-Nonce", "Wechatpay-Signature"} {
			header := parameter(t, parameters, name)
			t.Assert(header["in"], "header")
			t.Assert(header["required"], true)
		}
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

		generatedDir := filepath.Join(root, "..", "..", "docs", "vogo", "generated")
		actualContract, err := os.ReadFile(filepath.Join(generatedDir, "admin-api-contract.md"))
		t.AssertNil(err)
		runtimeOpenAPI, err := os.ReadFile(filepath.Join(root, "internal", "router", "admin-openapi.json"))
		t.AssertNil(err)

		t.Assert(string(actualContract), string(RenderMarkdown(spec)))
		t.Assert(string(runtimeOpenAPI), string(expectedOpenAPI))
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

func generatedOpenAPIDocument(t *gtest.T) map[string]interface{} {
	spec, err := Generate(projectRoot(t))
	t.AssertNil(err)
	raw, err := RenderOpenAPI(spec)
	t.AssertNil(err)
	var doc map[string]interface{}
	t.AssertNil(json.Unmarshal(raw, &doc))
	return doc
}

func TestMemberAuthenticationProtocolContracts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		doc := generatedOpenAPIDocument(t)
		for _, path := range []string{"security", "security/reauth/password", "identities/bind/confirm", "identities/unbind", "phone/bind", "phone/change", "phone/unbind", "password/set", "logout"} {
			method := "POST"
			if path == "security" {
				method = "GET"
			}
			op := operation(t, doc, method, "/api/v1/member/"+path)
			t.AssertNE(op["security"], nil)
		}
		apple := operation(t, doc, "POST", "/api/v1/member/oauth/callback/apple/{appRef}")
		t.AssertNE(nestedMap(t, apple, "requestBody", "content")["application/x-www-form-urlencoded"], nil)
		t.AssertNE(nestedMap(t, apple, "responses", "303", "headers")["Location"], nil)
		assertRawResponseContentType(t, doc, "POST", "/api/v1/member/oauth/callback/apple/{appRef}", "text/html")
		assertRawResponseContentType(t, doc, "GET", "/api/v1/member/qr/scan", "text/html")
		alipayPath := "/api/v1/member/oauth/events/alipay/{appRef}/{scope}"
		alipay := operation(t, doc, "POST", alipayPath)
		t.Assert(nestedMap(t, alipay, "requestBody", "content", "application/x-www-form-urlencoded", "schema", "additionalProperties")["type"], "string")
		assertRawResponseContentType(t, doc, "POST", alipayPath, "text/plain")
		t.AssertNE(nestedMap(t, alipay, "responses", "400", "content")["application/json"], nil)
	})
}

func TestMemberSMSRulesAreVisibleInGeneratedContract(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemas := nestedMap(t, generatedOpenAPIDocument(t), "components", "schemas")
		t.Assert(nestedMap(t, schemas, "admin.member.OAuthSMSConfigRes")["$ref"], "#/components/schemas/admin.member.OAuthSMSConfig")
		for _, schema := range []string{"admin.member.OAuthSMSSaveReq", "admin.member.OAuthSMSConfig"} {
			definition := nestedMap(t, schemas, schema)
			properties := nestedMap(t, definition, "properties")
			for _, rule := range []struct {
				name     string
				min, max float64
			}{{"codeExpireMinutes", 1, 30}, {"maxAttempts", 1, 10}, {"resendIntervalSeconds", 30, 300}} {
				field := nestedMap(t, properties, rule.name)
				t.Assert(field["type"], "integer")
				t.Assert(field["minimum"], rule.min)
				t.Assert(field["maximum"], rule.max)
			}
			t.Assert(stringSlice(definition["required"]), []string{"codeExpireMinutes", "maxAttempts", "resendIntervalSeconds"})
		}
	})
}

func nestedMap(t *gtest.T, current map[string]interface{}, keys ...string) map[string]interface{} {
	for _, key := range keys {
		value, ok := current[key]
		if !ok {
			t.Fatalf("missing key %q", key)
		}
		if items, ok := value.([]interface{}); ok {
			if len(items) == 0 {
				t.Fatalf("key %q contains an empty array", key)
			}
			current, ok = items[len(items)-1].(map[string]interface{})
			if !ok {
				t.Fatalf("key %q array does not contain objects", key)
			}
			continue
		}
		current, ok = value.(map[string]interface{})
		if !ok {
			t.Fatalf("key %q is not an object", key)
		}
	}
	return current
}

func operation(t *gtest.T, doc map[string]interface{}, method, route string) map[string]interface{} {
	return nestedMap(t, nestedMap(t, doc, "paths", route), strings.ToLower(method))
}

func parameter(t *gtest.T, parameters []interface{}, name string) map[string]interface{} {
	for _, raw := range parameters {
		item, ok := raw.(map[string]interface{})
		if ok && item["name"] == name {
			return item
		}
	}
	t.Fatalf("parameter %q was not generated", name)
	return nil
}

func assertRawResponseContentType(t *gtest.T, doc map[string]interface{}, method, route, contentType string) {
	responses := nestedMap(t, operation(t, doc, method, route), "responses")
	content := nestedMap(t, responses, "200", "content")
	t.Assert(content[contentType] != nil, true)
	text, err := json.Marshal(responses["200"])
	t.AssertNil(err)
	t.Assert(strings.Contains(string(text), "SuccessResponse"), false)
}

func stringSlice(value interface{}) []string {
	items, _ := value.([]interface{})
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.(string))
	}
	return result
}

func walkJSON(value interface{}, visit func(string)) {
	switch item := value.(type) {
	case map[string]interface{}:
		for _, child := range item {
			walkJSON(child, visit)
		}
	case []interface{}:
		for _, child := range item {
			walkJSON(child, visit)
		}
	case string:
		visit(item)
	}
}

// permission.go 里写了规则、却没有对应接口的（接口删了规则没删），生成契约时报错，避免权限表里留下无主规则。
func TestUnmatchedPermissionRulesListsRulesWithoutRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rules := map[string]string{
			"GET /admin/user/list":               "system:user:list",
			"POST /admin/user/edit":              "system:user:edit",
			"GET /admin/platform/removed/list":   "tenant:removed:list",
			"POST /admin/platform/removed/close": "tenant:removed:close",
		}
		endpoints := []Endpoint{
			{Method: "GET", Path: "/api/v1/admin/user/list"},
			{Method: "POST", Path: "/api/v1/admin/user/edit"},
			{Method: "GET", Path: "/api/v1/member/profile"},
		}
		t.Assert(unmatchedPermissionRules(rules, endpoints), []string{"GET /admin/platform/removed/list", "POST /admin/platform/removed/close"})
		t.Assert(len(unmatchedPermissionRules(map[string]string{"GET /admin/user/list": "system:user:list"}, endpoints)), 0)
	})
}
