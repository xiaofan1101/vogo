package apisweep

import (
	"fmt"

	systemopenapi "vogo/internal/service/system/openapi"
)

// 开放接口的用例：任务触发（/job/trigger）。
// 调用方凭开放接口 Token（Authorization: Bearer）调用；测试数据里的 Token 和 publicKey 都是占位值（签名对不上），
// 所以按后台真实流程现签：建一个带开放接口权限的角色，把接口注册改成 Token 模式并启用，再签发绑定任务的 Token。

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

// portalOpenAPICodes 是巡检用到的全部开放接口权限，新建的角色一次带上。
var portalOpenAPICodes = []any{systemopenapi.OpenAPIJobTrigger}

// portalOpenAPI 是这轮巡检建的开放接口角色和 Token 要绑定的任务。
type portalOpenAPI struct {
	roleID string
	jobID  string
}

var portalOpenAPIs perSweep[portalOpenAPI]

// openAPIScope 第一次用时把开放接口的注册改成 Token 模式并启用，再建角色（角色只能授予已注册并启用的开放接口）。
func openAPIScope(c *caseCtx) *portalOpenAPI {
	return portalOpenAPIs.get(c, func() *portalOpenAPI {
		for _, code := range portalOpenAPICodes {
			registerOpenAPITokenMode(c, fmt.Sprint(code))
		}
		return &portalOpenAPI{roleID: openAPIRole(c),
			jobID: c.value("SELECT id FROM shared.job_definition WHERE tenant_id = $1 AND code = $2 AND deleted_at IS NULL", testTenant, portalJobCode)}
	})
}

// openAPICaller 每次调用前签发一个新 Token（巡检里轮换、删除 Token 的用例会作废最近签发的那个），并确认接口注册仍是
// Token 模式且启用（编辑接口注册的用例会把注册改回测试数据的原值：公开模式、停用）。
func openAPICaller(c *caseCtx, code string, scope map[string]any) *identity {
	st := openAPIScope(c)
	registerOpenAPITokenMode(c, code)
	scope["roleId"] = st.roleID
	return &identity{name: "开放接口 Token", host: testTenantHost, token: saveOpenAPIToken(c, scope)}
}

// openAPIRole 用角色权限工作区新建一个只带开放接口权限的角色（测试数据里的角色都没有开放接口权限），返回角色编号。
// 保存接口不返回编号，按角色编码从库里读。
func openAPIRole(c *caseCtx) string {
	e := c.env()
	workspace := dataMap(c.call("GET /admin/role/workspace", e.tenant, request{query: map[string]any{"id": 0}}).Data)
	code := newPortalUsername("openapi_role")
	c.call("POST /admin/role/permissions/create", e.tenant, request{body: map[string]any{
		"catalogVersion": dataString(workspace, "catalogVersion"), "name": "接口巡检-开放接口", "code": code, "dataScope": 1,
		"status": 1, "menuIds": []any{}, "deptIds": []any{}, "fieldPermissions": []any{}, "apiPermissions": portalOpenAPICodes}})
	return c.value("SELECT id FROM shared.admin_role WHERE tenant_id = $1 AND code = $2", testTenant, code)
}

// registerOpenAPITokenMode 把接口注册改成 Token 模式并启用（测试数据里是公开模式、停用）；还没注册的新建一条。
func registerOpenAPITokenMode(c *caseCtx, code string) {
	e := c.env()
	body := map[string]any{"code": code, "name": "接口巡检-" + code, "authMode": "token", "status": 1}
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

// saveOpenAPIToken 签发一个启用的 Token，返回只在创建时给出一次的明文。
func saveOpenAPIToken(c *caseCtx, scope map[string]any) string {
	scope["name"] = newPortalUsername("openapi_token")
	scope["status"] = 1
	res := c.call("POST /admin/open-api/tokens/create", c.env().tenant, request{body: scope})
	return dataString(dataMap(res.Data), "token")
}

// caseJobTrigger 用绑定任务的 Token 触发任务，幂等键每次不同。任务要在启用的运行环境里执行，写阶段前面停用运行环境的用例
// 可能停用了它，触发前按后台流程重新启用。
func caseJobTrigger(c *caseCtx, req *request) {
	environment := c.value("SELECT runtime_environment_id FROM shared.job_definition WHERE tenant_id = $1 AND id = $2",
		testTenant, openAPIScope(c).jobID)
	c.call("POST /admin/agent-manager/environments/status", c.env().tenant, request{body: map[string]any{"ids": []any{environment}, "enabled": true}})
	req.body = map[string]any{"requestId": newPortalUsername("trigger"), "params": map[string]any{"source": "apisweep"}}
	req.as = openAPICaller(c, systemopenapi.OpenAPIJobTrigger, map[string]any{"jobId": openAPIScope(c).jobID})
}
