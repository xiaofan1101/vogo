package apisweep

import (
	systemopenapi "vogo/internal/service/system/openapi"
)

// 开放接口的用例：任务触发（/job/trigger）。
// 调用方凭应用的 Token（Authorization: Bearer）调用；测试数据里的 Token 和 publicKey 都是占位值（签名对不上），
// 所以按后台真实流程现签：把接口注册改成 Token 模式并启用，建一个授权了该接口并绑定任务的自有应用，再签发 Token。

func init() {
	registerCases(map[string]caseFunc{
		// 测试数据里平台租户没有登记接口，巡检在平台租户新建一条再删掉。
		"POST /admin/open-api/apis/create": func(c *caseCtx, req *request) {
			req.as = &c.env().platform
			req.body = map[string]any{"code": systemopenapi.OpenAPIJobTrigger, "name": "巡检触发任务", "authMode": "token", "status": 1}
		},
		"POST /admin/open-api/apis/delete": func(c *caseCtx, req *request) {
			req.as = &c.env().platform
			rows, _ := dataMap(c.call("GET /admin/open-api/apis", *req.as, request{}).Data)["items"].([]any)
			for _, item := range rows {
				if row := dataMap(item); dataString(row, "code") == systemopenapi.OpenAPIJobTrigger && dataString(row, "id") != "0" {
					req.body = map[string]any{"ids": []any{row["id"]}}
					return
				}
			}
		},
		"POST /job/trigger": caseJobTrigger,
	})
}

// portalJobCode 是测试数据里允许接口触发的 HTTP 任务。
const portalJobCode = "vt_job_http_api"

var portalJobIDs perSweep[string]

func portalJobID(c *caseCtx) string {
	return *portalJobIDs.get(c, func() *string {
		id := c.value("SELECT id FROM shared.job_definition WHERE tenant_id = $1 AND code = $2 AND deleted_at IS NULL", testTenant, portalJobCode)
		return &id
	})
}

// jobScope 是绑定测试任务的业务范围。
func jobScope(c *caseCtx) map[string]any {
	return map[string]any{"jobId": portalJobID(c)}
}

// openAPICaller 每次调用前新建一个只授权 code 的自有应用并签发 Token（巡检里停用、删除应用和 Token 的用例会作废别的），
// 并确认接口注册仍是 Token 模式且启用（编辑接口注册的用例会改动注册）。
func openAPICaller(c *caseCtx, code string, scope map[string]any) *identity {
	registerOpenAPITokenMode(c, code)
	appID := createOpenAPIApp(c, []any{code}, scope)
	return &identity{name: "开放接口 Token", host: testTenantHost, token: issueOpenAPIToken(c, appID)}
}

// registerOpenAPITokenMode 把接口注册改成 Token 模式、启用并开放给开发者申请；还没注册的新建一条。
func registerOpenAPITokenMode(c *caseCtx, code string) {
	e := c.env()
	body := map[string]any{"code": code, "name": "接口巡检-" + code, "authMode": "token", "status": 1, "developerVisible": true}
	apis, _ := dataMap(c.call("GET /admin/open-api/apis", e.tenant, request{}).Data)["items"].([]any)
	for _, item := range apis {
		if row := dataMap(item); dataString(row, "code") == code && dataString(row, "id") != "0" {
			body["id"] = dataString(row, "id")
			c.call("POST /admin/open-api/apis/update", e.tenant, request{body: body})
			return
		}
	}
	c.call("POST /admin/open-api/apis/create", e.tenant, request{body: body})
}

// openAPIAppBody 是新建自有应用的请求体：授权 codes 和业务范围，不限来源 IP，额度取上限。
func openAPIAppBody(codes []any, scope map[string]any) map[string]any {
	body := map[string]any{"name": newPortalUsername("openapi_app"), "description": "接口巡检", "status": "active", "apiCodes": codes,
		"ipAllowlist": []any{}, "ipAllowlistRequired": false, "rateLimitPerMinute": 6000, "dailyQuota": 0,
		"contactEmail": "ops@example.com", "remark": "", "jobId": "0"}
	for key, value := range scope {
		body[key] = value
	}
	return body
}

// createOpenAPIApp 用后台接口新建一个启用的自有应用，返回应用编号。
func createOpenAPIApp(c *caseCtx, codes []any, scope map[string]any) string {
	res := c.call("POST /admin/open-api/apps/create", c.env().tenant, request{body: openAPIAppBody(codes, scope)})
	return dataString(dataMap(res.Data), "id")
}

// issueOpenAPIToken 给自有应用签发一个不过期的 Token，返回只在创建时给出一次的明文。
func issueOpenAPIToken(c *caseCtx, appID string) string {
	res := c.call("POST /admin/open-api/app-tokens/create", c.env().tenant, request{body: map[string]any{
		"appId": appID, "name": newPortalUsername("openapi_token"), "expiresAt": "", "remark": ""}})
	return dataString(dataMap(res.Data), "token")
}

// caseJobTrigger 用绑定任务的 Token 触发任务，幂等键每次不同。任务要在启用的运行环境里执行，写阶段前面停用运行环境的用例
// 可能停用了它，触发前按后台流程重新启用。
func caseJobTrigger(c *caseCtx, req *request) {
	environment := c.value("SELECT runtime_environment_id FROM shared.job_definition WHERE tenant_id = $1 AND id = $2",
		testTenant, portalJobID(c))
	c.call("POST /admin/agent-manager/environments/status", c.env().tenant, request{body: map[string]any{"ids": []any{environment}, "enabled": true}})
	req.body = map[string]any{"requestId": newPortalUsername("trigger"), "params": map[string]any{"source": "apisweep"}}
	req.as = openAPICaller(c, systemopenapi.OpenAPIJobTrigger, jobScope(c))
}
