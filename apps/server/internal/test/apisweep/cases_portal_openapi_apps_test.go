package apisweep

import (
	"time"

	systemopenapi "vogo/internal/service/system/openapi"
)

// 应用、应用 Token 和开发者中心的用例。后台用测试租户管理员；开发者中心用测试租户会员（测试数据里已是开发者，邮箱已验证，
// 测试租户开放了开发者中心）。会改状态、删数据或占 Token 名额的用例都现建自己的应用，不碰测试数据里的应用。

const (
	// sweepTenantApp 是测试数据里启用的自有应用（授权了触发任务）。
	sweepTenantApp = "9000000000513000001"
	// sweepDeveloperApp 是测试数据里开发者已启用的应用（要求来源 IP 白名单）。
	sweepDeveloperApp = "9000000000513000005"
)

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/open-api/apps/create": func(c *caseCtx, req *request) {
			registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
			req.as = &c.env().tenant
			req.body = openAPIAppBody([]any{systemopenapi.OpenAPIJobTrigger}, jobScope(c))
		},
		"POST /admin/open-api/apps/update": func(c *caseCtx, req *request) {
			registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
			req.as = &c.env().tenant
			req.body = openAPIAppBody([]any{systemopenapi.OpenAPIJobTrigger}, jobScope(c))
			req.body["id"] = sweepJobApp(c)
		},
		"POST /admin/open-api/apps/status": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = map[string]any{"ids": []any{sweepJobApp(c)}, "status": "disabled"}
		},
		"POST /admin/open-api/apps/delete": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = map[string]any{"ids": []any{sweepJobApp(c)}}
		},
		"POST /admin/open-api/apps/review": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = reviewBody(c, pendingDeveloperApp(c))
		},
		"GET /admin/open-api/apps/detail": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query = map[string]any{"id": sweepTenantApp}
		},
		"GET /admin/open-api/app-tokens": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query = map[string]any{"appId": sweepTenantApp}
		},
		"POST /admin/open-api/app-tokens/create": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = map[string]any{"appId": sweepJobApp(c), "name": newPortalUsername("openapi_token"), "expiresAt": "", "remark": ""}
		},
		"POST /admin/open-api/app-tokens/rotate": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = map[string]any{"id": sweepAppToken(c), "grace": "1h", "expiresAt": ""}
		},
		"POST /admin/open-api/app-tokens/delete": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.body = map[string]any{"ids": []any{sweepAppToken(c)}}
		},
		"GET /admin/open-api/usage": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query = usageQuery(sweepTenantApp)
		},
		// 选项：只填必填项时列任务，填满时按名称搜开发者。
		"GET /admin/open-api/options": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query = map[string]any{"kind": "job"}
			if c.variant == variantFull {
				req.query = map[string]any{"kind": "developer", "keyword": "合作方"}
			}
		},
		"GET /admin/open-api/apis/doc": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query = map[string]any{"code": systemopenapi.OpenAPIJobTrigger}
		},

		"GET /developer/docs": func(c *caseCtx, req *request) {
			registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
		},
		"GET /developer/docs/detail": func(c *caseCtx, req *request) {
			registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
			req.query = map[string]any{"code": systemopenapi.OpenAPIJobTrigger}
		},
		"POST /developer/profile/save": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = developerProfileBody(c)
		},
		"GET /developer/apps/detail": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.query = map[string]any{"id": sweepDeveloperApp}
		},
		"POST /developer/apps/create": func(c *caseCtx, req *request) {
			registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
			req.as = &c.env().member
			req.body = developerAppBody()
		},
		"POST /developer/apps/update": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"id": sweepDeveloperApp, "name": "租户测试-开发者已启用应用", "description": "接口巡检修改",
				"ipAllowlist": []any{"203.0.113.0/24"}}
		},
		"POST /developer/apps/request": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"id": rejectedDeveloperApp(c), "apiCodes": []any{systemopenapi.OpenAPIJobTrigger},
				"reason": "接口巡检：驳回后重新申请"}
		},
		"POST /developer/apps/delete": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"id": pendingDeveloperApp(c)}
		},
		"GET /developer/apps/tokens": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.query = map[string]any{"appId": sweepDeveloperApp}
		},
		"POST /developer/apps/tokens/create": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"appId": developerTokenApp(c), "name": newPortalUsername("developer_token"),
				"expiresAt": developerTokenExpiry(), "remark": ""}
		},
		"POST /developer/apps/tokens/rotate": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"id": developerToken(c), "grace": "1h", "expiresAt": developerTokenExpiry()}
		},
		"POST /developer/apps/tokens/delete": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.body = map[string]any{"id": developerToken(c)}
		},
		"GET /developer/apps/logs": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			if c.variant == variantFull {
				req.query = map[string]any{"appId": sweepDeveloperApp, "page": 1, "pageSize": 20, "result": "ok"}
			}
		},
		"GET /developer/apps/usage": func(c *caseCtx, req *request) {
			req.as = &c.env().member
			req.query = usageQuery(sweepDeveloperApp)
		},
	})
}

// usageQuery 查最近 30 天（UTC）的用量。
func usageQuery(appID string) map[string]any {
	now := time.Now().UTC()
	return map[string]any{"appId": appID, "from": now.AddDate(0, 0, -29).Format(time.DateOnly), "to": now.Format(time.DateOnly)}
}

// sweepJobApp 现建一个授权了触发任务的自有应用，给会改状态或删除的用例用。
func sweepJobApp(c *caseCtx) string {
	registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
	return createOpenAPIApp(c, []any{systemopenapi.OpenAPIJobTrigger}, jobScope(c))
}

// sweepAppToken 给现建的自有应用签发一个 Token，返回 Token 编号。
func sweepAppToken(c *caseCtx) string {
	res := c.call("POST /admin/open-api/app-tokens/create", c.env().tenant, request{body: map[string]any{
		"appId": sweepJobApp(c), "name": newPortalUsername("openapi_token"), "expiresAt": "", "remark": ""}})
	return dataString(dataMap(res.Data), "id")
}

// developerProfileBody 保存开发者资料并同意当前版本的开发者协议（协议被别的用例改过时版本会变）。
func developerProfileBody(c *caseCtx) map[string]any {
	profile := dataMap(c.call("GET /developer/profile", c.env().member, request{}).Data)
	return map[string]any{"displayName": "租户测试-合作方科技", "contactName": "张三", "website": "https://partner.example.com",
		"agreed": true, "agreementVersion": dataString(profile, "currentAgreementVersion")}
}

func developerAppBody() map[string]any {
	return map[string]any{"name": newPortalUsername("developer_app"), "description": "接口巡检",
		"apiCodes": []any{systemopenapi.OpenAPIJobTrigger}, "reason": "接口巡检：触发任务"}
}

// pendingDeveloperApp 由开发者现建一个待审批的应用，返回应用编号。
func pendingDeveloperApp(c *caseCtx) string {
	registerOpenAPITokenMode(c, systemopenapi.OpenAPIJobTrigger)
	res := c.call("POST /developer/apps/create", c.env().member, request{body: developerAppBody()})
	return dataString(dataMap(res.Data), "id")
}

// reviewBody 通过申请：授权触发任务，绑定测试任务。
func reviewBody(c *caseCtx, appID string) map[string]any {
	body := map[string]any{"id": appID, "approve": true, "reviewRemark": "接口巡检通过", "apiCodes": []any{systemopenapi.OpenAPIJobTrigger},
		"ipAllowlist": []any{}, "ipAllowlistRequired": false, "rateLimitPerMinute": 6000, "dailyQuota": 0}
	for key, value := range jobScope(c) {
		body[key] = value
	}
	return body
}

// approvedDeveloperApp 由开发者现建应用、后台审批通过，返回应用编号。
func approvedDeveloperApp(c *caseCtx) string {
	appID := pendingDeveloperApp(c)
	c.call("POST /admin/open-api/apps/review", c.env().tenant, request{body: reviewBody(c, appID)})
	return appID
}

// rejectedDeveloperApp 由开发者现建应用、后台驳回，返回应用编号。
func rejectedDeveloperApp(c *caseCtx) string {
	appID := pendingDeveloperApp(c)
	body := reviewBody(c, appID)
	body["approve"], body["reviewRemark"] = false, "接口巡检驳回"
	c.call("POST /admin/open-api/apps/review", c.env().tenant, request{body: body})
	return appID
}

var developerTokenApps perSweep[string]

// developerTokenApp 是这轮巡检给开发者签发 Token 用的应用。每次用前撤销它的全部 Token，免得超出每个应用 2 个有效 Token 的上限；
// 也重新同意一次开发者协议（别的用例可能改了协议）。
func developerTokenApp(c *caseCtx) string {
	appID := *developerTokenApps.get(c, func() *string {
		id := approvedDeveloperApp(c)
		return &id
	})
	c.call("POST /developer/profile/save", c.env().member, request{body: developerProfileBody(c)})
	tokens, _ := dataMap(c.call("GET /developer/apps/tokens", c.env().member, request{query: map[string]any{"appId": appID}}).Data)["items"].([]any)
	for _, item := range tokens {
		c.call("POST /developer/apps/tokens/delete", c.env().member, request{body: map[string]any{"id": dataString(dataMap(item), "id")}})
	}
	return appID
}

// developerToken 在开发者的 Token 应用上签发一个 Token，返回 Token 编号。
func developerToken(c *caseCtx) string {
	res := c.call("POST /developer/apps/tokens/create", c.env().member, request{body: map[string]any{"appId": developerTokenApp(c),
		"name": newPortalUsername("developer_token"), "expiresAt": developerTokenExpiry(), "remark": ""}})
	return dataString(dataMap(res.Data), "id")
}

// developerTokenExpiry 是开发者 Token 的到期时间：开发者签发必须设到期时间。
func developerTokenExpiry() string {
	return time.Now().UTC().AddDate(0, 0, 90).Format(time.RFC3339)
}
