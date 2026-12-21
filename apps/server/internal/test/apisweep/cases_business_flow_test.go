package apisweep

import (
	"fmt"
	"time"
)

// ---- 流程中心 ----

// bizFlowAssignee 返回一个能当审批人、委托人的启用用户（不是测试租户管理员自己：发起人不能审批自己的申请）。
func bizFlowAssignee(c *caseCtx) string {
	res := c.call("GET /admin/flow-center/options", c.env().tenant, request{query: map[string]any{"kind": "users"}})
	for _, item := range bizItemsOf(res) {
		if id := bizText(item["id"]); id != "" && id != bizTenantAdminText {
			return id
		}
	}
	return ""
}

// bizFlowHandler 新建一个有「办理流程任务」权限的员工（给他测试租户管理员的角色），返回编号：转交、委托只能给能办理的人。
func bizFlowHandler(c *caseCtx) string {
	username := fmt.Sprintf("apisweep_flow%d", bizSeq())
	c.call("POST /admin/user/create", c.env().tenant, request{body: map[string]any{
		"username": username, "password": sweepPassword, "realName": "接口巡检委托人", "status": bizStatusEnabled,
		"roleIds": []any{bizTenantAdminRoleID(c)},
	}})
	return c.value("SELECT id FROM shared.admin_user WHERE tenant_id = $1 AND username = $2", testTenant, username)
}

// bizTenantAdminRoleID 返回测试租户管理员的一个角色：流程只允许授权角色里的成员发起。从测试库读，
// 经用户列表查会把别的员工收集进编号池，影响用户、角色模块的自动填法。
func bizTenantAdminRoleID(c *caseCtx) string {
	return c.value(`SELECT role_id FROM shared.admin_user_role WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL
		ORDER BY role_id LIMIT 1`, testTenant, tenantAdminID)
}

// bizFlowDefinitionBody 构造可发布的流程草稿，发起角色是管理员的角色。
func bizFlowDefinitionBody(c *caseCtx) map[string]any {
	n := bizSeq()
	config := map[string]any{
		"fields": []any{map[string]any{"key": "reason", "label": "原因", "type": "text", "required": true}},
		"steps": []any{map[string]any{"key": "approve", "name": "审批", "kind": "approval", "mode": "any",
			"assigneeType": "users", "userIds": []any{bizFlowAssignee(c)}, "roleIds": []any{}, "dueHours": 24}},
	}
	return map[string]any{
		"code": fmt.Sprintf("apisweep_flow_%d", n), "name": fmt.Sprintf("接口巡检流程%d", n), "category": "巡检",
		"description": "接口巡检新建的流程", "enabled": true, "config": config, "roleIds": []any{bizTenantAdminRoleID(c)},
	}
}

func bizSaveFlowDefinition(c *caseCtx) string {
	res := c.call("POST /admin/flow-center/definitions/create", c.env().tenant, request{body: bizFlowDefinitionBody(c)})
	return bizText(bizDataOf(res)["id"])
}

// bizFlowRevisionNew 是新建流程草稿的版本号（表默认值），发布时要带上。
const bizFlowRevisionNew = 1

func bizPublishedFlow(c *caseCtx) string {
	id := bizSaveFlowDefinition(c)
	c.call("POST /admin/flow-center/definitions/publish", c.env().tenant, request{body: map[string]any{"id": id, "revision": bizFlowRevisionNew}})
	return id
}

func bizFlowStartBody(definitionID string) map[string]any {
	n := bizSeq()
	return map[string]any{"definitionId": definitionID, "title": fmt.Sprintf("接口巡检申请%d", n),
		"businessKey": fmt.Sprintf("APISWEEP-%d", n), "requestKey": bizRequestKey(), "priority": "normal",
		"formData": map[string]any{"reason": "接口巡检"}}
}

// bizStartedFlow 发布一个流程并由测试租户管理员发起，返回流程实例编号。
func bizStartedFlow(c *caseCtx) string {
	res := c.call("POST /admin/flow-center/instances/start", c.env().tenant, request{body: bizFlowStartBody(bizPublishedFlow(c))})
	return bizText(bizDataOf(res)["id"])
}

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/flow-center/definitions/create": func(c *caseCtx, req *request) {
			req.body = bizFlowDefinitionBody(c)
		},
		"POST /admin/flow-center/definitions/publish": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizSaveFlowDefinition(c), "revision": bizFlowRevisionNew}
		},
		"POST /admin/flow-center/instances/start": func(c *caseCtx, req *request) {
			req.body = bizFlowStartBody(bizPublishedFlow(c))
		},
		"GET /admin/flow-center/instances/detail": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query["id"] = bizStartedFlow(c)
		},
		// 发起人撤回自己的申请：要带实例当前的版本号（详情里读）。
		"POST /admin/flow-center/instances/action": func(c *caseCtx, req *request) {
			id := bizStartedFlow(c)
			detail := c.call("GET /admin/flow-center/instances/detail", c.env().tenant, request{query: map[string]any{"id": id}})
			instance, _ := bizDataOf(detail)["instance"].(map[string]any)
			req.body = map[string]any{"id": id, "action": "cancel", "comment": "接口巡检撤回", "requestKey": bizRequestKey(),
				"revision": instance["revision"]}
		},
		// 委托要有起止时间（一年以内）和当前版本号；被委托人要有办理流程任务的权限，新建一个带管理员角色的员工。
		"POST /admin/flow-center/delegation/update": func(c *caseCtx, req *request) {
			current := bizDataOf(c.call("GET /admin/flow-center/delegation", c.env().tenant, request{}))
			now := time.Now().UTC()
			req.body = map[string]any{"delegateId": bizFlowHandler(c), "startsAt": now.Format(time.RFC3339),
				"endsAt": now.AddDate(0, 0, 7).Format(time.RFC3339), "enabled": true, "revision": current["revision"]}
		},
	})
}

// ---- 会员 ----

// bizNewMember 新建一个会员并按用户名查出编号。修改、重置密码只在巡检自己建的会员上做。
func bizNewMember(c *caseCtx) portalMember {
	username := fmt.Sprintf("apisweep_m%d", bizSeq())
	c.call("POST /admin/member/create", c.env().tenant, request{body: map[string]any{
		"username": username, "password": sweepPassword, "nickname": "接口巡检会员", "status": bizStatusEnabled,
	}})
	res := c.call("GET /admin/member/list", c.env().tenant, request{query: bizPageQuery(map[string]any{"keyword": username})})
	return portalMember{id: bizFirstField(res, "id"), username: username}
}

// bizPlatformOAuthAppBody 是平台第三方登录应用（GitHub）：客户端编号每次不同，身份命名空间不会和已有应用冲突。
func bizPlatformOAuthAppBody() map[string]any {
	return map[string]any{"provider": "github", "name": fmt.Sprintf("接口巡检 GitHub 应用%d", bizSeq()),
		"clientId": fmt.Sprintf("apisweep-platform-%d", bizSeq()), "clientSecret": "apisweep-client-secret",
		"subjectType": "id", "status": bizStatusEnabled}
}

func bizNewPlatformOAuthApp(c *caseCtx) string {
	res := c.call("POST /admin/member/oauth/platform/apps/create", c.env().platform, request{body: bizPlatformOAuthAppBody()})
	return bizText(bizDataOf(res)["id"])
}

// bizTenantOAuthProviderBody 是租户自建的 GitHub 登录配置；启用时会替换已有的主配置，迁移期填 1 天。
func bizTenantOAuthProviderBody() map[string]any {
	return map[string]any{"provider": "github", "name": "接口巡检 GitHub 登录", "mode": "custom",
		"clientId": fmt.Sprintf("apisweep-tenant-%d", bizSeq()), "clientSecret": "apisweep-client-secret",
		"subjectType": "id", "status": bizStatusEnabled, "allowRegistration": false, "migrationDays": 1}
}

// bizOauthNewVersion 是新建的登录配置、平台应用的版本号，编辑时要带上。
const bizOauthNewVersion = 1

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/member/update": func(c *caseCtx, req *request) {
			member := bizNewMember(c)
			req.body = map[string]any{"id": member.id, "username": member.username, "nickname": "接口巡检修改会员", "status": bizStatusEnabled}
		},
		// 有菜单授权的分组不能删：删一个巡检新建、没有菜单的分组。
		"POST /admin/member/group/delete": func(c *caseCtx, req *request) {
			n := bizSeq()
			res := c.call("POST /admin/member/group/create", c.env().tenant, request{body: map[string]any{
				"name": fmt.Sprintf("接口巡检分组%d", n), "code": fmt.Sprintf("apisweep_group_%d", n), "status": bizStatusEnabled,
			}})
			req.body = map[string]any{"ids": []any{bizText(bizDataOf(res)["id"])}}
		},
		// 发布一条巡检新建的草稿通知（发给全部会员），状态只接受 1、2。
		"POST /admin/member/notice/status": func(c *caseCtx, req *request) {
			res := c.call("POST /admin/member/notice/create", c.env().tenant, request{body: map[string]any{
				"title": fmt.Sprintf("接口巡检会员通知%d", bizSeq()), "content": "接口巡检发布的会员通知", "targetType": "all",
				"status": bizStatusDisabled,
			}})
			req.body = map[string]any{"ids": []any{bizText(bizDataOf(res)["id"])}, "status": bizStatusEnabled}
		},
		"POST /admin/member/points/adjust": func(_ *caseCtx, req *request) {
			req.body["requestId"] = bizRequestKey()
		},
		"GET /admin/member/security": func(c *caseCtx, req *request) { req.query = map[string]any{"id": bizNewMember(c).id} },
		"POST /admin/member/security": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewMember(c).id}, "action": "require"}
		},
		"POST /admin/member/reset-mfa": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizNewMember(c).id}
			sysStepUp(c, req, c.env().tenant)
		},
		"POST /admin/member/reset-password": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizNewMember(c).id, "password": sweepPassword}
		},
		// 原样存回当前配置（保持停用，不需要短信渠道和模板）：版本号要和读到的一致。
		"POST /admin/member/sms-login/config/update": func(c *caseCtx, req *request) {
			config := bizDataOf(c.call("GET /admin/member/sms-login/config", c.env().tenant, request{}))
			config["enabled"] = false
			req.body = config
		},
		// 平台应用只能由平台管理员维护：编辑填法改一个刚建的应用（带版本号），新建填法建一个新的。
		"POST /admin/member/oauth/platform/apps/create": writeMemberPlatformappsCase,
		"POST /admin/member/oauth/platform/apps/update": writeMemberPlatformappsCase,
		"POST /admin/member/oauth/platform/grant": func(c *caseCtx, req *request) {
			req.as = &c.env().platform
			req.body = map[string]any{"appId": bizNewPlatformOAuthApp(c), "tenantId": testTenant, "enabled": true}
		},
		"POST /admin/member/oauth/providers/create": writeMemberProvidersCase,
		"POST /admin/member/oauth/providers/update": writeMemberProvidersCase,
	})
}

// ---- 监控告警 ----

// bizAlertRuleBody 是一条站内信通知测试租户管理员的告警规则（指标、比较符都是支持的值）。
func bizAlertRuleBody() map[string]any {
	const (
		threshold       = 50
		windowMinutes   = 5
		cooldownSeconds = 600
	)
	return map[string]any{"name": fmt.Sprintf("接口巡检告警规则%d", bizSeq()), "metric": "request.error_rate", "comparator": ">=",
		"threshold": threshold, "windowMinutes": windowMinutes, "consecutiveHits": 1, "cooldownSeconds": cooldownSeconds,
		"channels": []any{"inbox"}, "receivers": []any{bizTenantAdminText}, "status": bizStatusEnabled,
		"remark": "接口巡检新建"}
}

func bizNewAlertRule(c *caseCtx) string {
	res := c.call("POST /admin/monitor/alert-rules/create", c.env().tenant, request{body: bizAlertRuleBody()})
	return bizText(bizDataOf(res)["id"])
}

// bizAlertIncidentWith 返回测试租户一条指定状态的告警事件（测试数据里有告警中、已确认的事件）。
func bizAlertIncidentWith(c *caseCtx, status string) string {
	res := c.call("GET /admin/monitor/alert-incidents/list", c.env().tenant, request{query: bizPageQuery(map[string]any{"status": status})})
	return bizFirstField(res, "id")
}

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/monitor/alert-rules/create": writeMonitorAlertruleCase,
		"POST /admin/monitor/alert-rules/update": writeMonitorAlertruleCase,
		"POST /admin/monitor/alert-rules/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewAlertRule(c)}, "status": bizStatusDisabled}
		},
		"POST /admin/monitor/alert-rules/silence": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewAlertRule(c)}, "until": time.Now().Add(time.Hour).Format(time.RFC3339)}
		},
		"POST /admin/monitor/alert-rules/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewAlertRule(c)}}
		},
		// 站内信渠道的接收人是用户编号，测试发给测试租户管理员自己。
		"POST /admin/monitor/alert-rules/test-channel": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"channel": "inbox", "receiver": bizTenantAdminText}
		},
		"POST /admin/monitor/alert-incidents/acknowledge": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizAlertIncidentWith(c, "firing")}}
		},
		"POST /admin/monitor/alert-incidents/resolve": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizAlertIncidentWith(c, "acknowledged")}
		},
	})
}

func writeMemberPlatformappsCase(c *caseCtx, req *request) {
	req.as = &c.env().platform
	body := bizPlatformOAuthAppBody()
	if c.variant == variantUpdate {
		created := c.call("POST /admin/member/oauth/platform/apps/create", c.env().platform, request{body: body})
		body["id"], body["version"] = bizText(bizDataOf(created)["id"]), bizOauthNewVersion
		body["name"] = "接口巡检 GitHub 应用（已编辑）"
	}
	req.body = body
}

func writeMemberProvidersCase(c *caseCtx, req *request) {
	body := bizTenantOAuthProviderBody()
	if c.variant == variantUpdate {
		created := bizTenantOAuthProviderBody()
		res := c.call("POST /admin/member/oauth/providers/create", c.env().tenant, request{body: created})
		body = created
		body["id"], body["version"] = bizText(bizDataOf(res)["id"]), bizOauthNewVersion
		body["clientSecret"] = ""
	}
	req.body = body
}

func writeMonitorAlertruleCase(c *caseCtx, req *request) {
	body := bizAlertRuleBody()
	if c.variant == variantUpdate {
		body["id"] = bizNewAlertRule(c)
	}
	req.body = body
}
