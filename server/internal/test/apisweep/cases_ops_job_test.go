package apisweep

import (
	"encoding/base64"
	"maps"
)

// 任务中心的用例：用接口建一个巡检自己的运行环境和 HTTP 任务（不调度），手动触发得到执行记录，再查详情、日志、分片。
// 测试数据里的执行记录触发参数写不出密文（只能是 {}），详情接口解不开，所以详情等都用巡检触发的执行。
// 巡检没有在线 Agent，触发的执行一直排队；排队的执行会挡住停用它所在的运行环境、Agent 配置，所以任务放在巡检自己的
// 运行环境里（不挡别的接口停用测试数据的默认运行环境），读完的执行立刻取消，写阶段留下的在取消接口的用例里取消。

const (
	// opsJobURL 只是保存在任务里的请求地址：没有在线 Agent，任务不会真的发出请求。
	opsJobURL               = "https://example.com/apisweep"
	opsJobTimeoutSeconds    = 60
	opsJobCooldownSeconds   = 300
	opsJobReason            = "接口巡检"
	opsJobExecutionQueued   = "queued"
	opsJobAlertChannelInbox = "inbox"
)

// opsJobFixture 是任务中心用例共用的前置数据。
type opsJobFixture struct {
	envID, configID    string // 巡检的运行环境和它的 Task Agent 配置：触发要求两者都启用
	jobID, jobCode     string
	executionID, shard string // 巡检触发的一次执行（已取消）和它的分片
}

func opsJobFixtureOf(c *caseCtx) *opsJobFixture {
	st := opsStateOf(c)
	if st.jc != nil {
		return st.jc
	}
	fx := &opsJobFixture{jobCode: opsUnique("apisweep_job_")}
	// 新建运行环境时自动带一份启用的 Task Agent 配置。
	fx.envID = opsID(opsTenant(c, "POST /admin/agent-manager/environments/create", nil,
		map[string]any{"code": opsUnique("apisweep-job-"), "name": "接口巡检任务运行环境", "enabled": true}))
	configs := opsItems(opsTenant(c, "GET /admin/job-center/agent-configurations", map[string]any{"environmentId": fx.envID}, nil))
	if len(configs) > 0 {
		fx.configID = opsText(configs[0]["id"])
	}
	fx.jobID = opsID(opsTenant(c, "POST /admin/job-center/jobs/create", nil, opsJobBody(fx, "")))
	st.jc = fx
	fx.executionID = opsJobTrigger(c, fx)
	detail := opsData(opsTenant(c, "GET /admin/job-center/executions/detail", map[string]any{"id": fx.executionID}, nil))
	if shards := opsList(detail["shards"]); len(shards) > 0 {
		fx.shard = opsText(shards[0]["id"])
	}
	opsJobCancel(c, fx.executionID)
	return fx
}

// opsJobBody 是巡检任务：HTTP 类型、不调度（只手动触发）、启用；id 为空时新建。
func opsJobBody(fx *opsJobFixture, id string) map[string]any {
	body := map[string]any{
		"environmentId": fx.envID, "code": fx.jobCode, "name": "接口巡检任务", "description": opsJobReason,
		"triggerType": "none", "handlerType": "http", "handlerParams": map[string]any{"url": opsJobURL, "method": "GET"},
		"timeoutSeconds": opsJobTimeoutSeconds, "shardCount": 1, "maxConcurrency": 1, "enabled": true,
	}
	if id != "" {
		body["id"] = id
	}
	return body
}

// opsJobRunnable 让巡检任务能触发：运行环境、Task Agent 配置、任务都要启用（写阶段的启停接口可能把它们停用了）。
func opsJobRunnable(c *caseCtx, fx *opsJobFixture) {
	opsTenant(c, "POST /admin/agent-manager/environments/status", nil, map[string]any{"ids": []any{fx.envID}, "enabled": true})
	if fx.configID != "" {
		opsTenant(c, "POST /admin/job-center/agent-configurations/status", nil, map[string]any{"ids": []any{fx.configID}, "enabled": true})
	}
	opsTenant(c, "POST /admin/job-center/jobs/status", nil, map[string]any{"ids": []any{fx.jobID}, "enabled": true})
}

// opsJobTrigger 手动触发巡检任务，返回执行编号。
func opsJobTrigger(c *caseCtx, fx *opsJobFixture) string {
	opsJobRunnable(c, fx)
	res := opsTenant(c, "POST /admin/job-center/jobs/trigger", nil, map[string]any{"id": fx.jobID})
	return opsText(opsData(res)["executionId"])
}

func opsJobCancel(c *caseCtx, executionID string) {
	opsTenant(c, "POST /admin/job-center/executions/cancel", nil, map[string]any{"id": executionID, "reason": opsJobReason})
}

// opsJobQueuedExecutions 是巡检任务还在排队的执行（写阶段的触发、重试留下的）。
func opsJobQueuedExecutions(c *caseCtx, fx *opsJobFixture) []string {
	res := opsTenant(c, "GET /admin/job-center/executions",
		map[string]any{"jobId": fx.jobID, "status": opsJobExecutionQueued, "page": 1, "pageSize": 20}, nil)
	ids := make([]string, 0)
	for _, item := range opsItems(res) {
		ids = append(ids, opsText(item["id"]))
	}
	return ids
}

// opsJobAlertRuleBody 是巡检任务的站内信告警规则，接收人是测试租户管理员。
func opsJobAlertRuleBody(fx *opsJobFixture) map[string]any {
	return map[string]any{"name": opsUnique("接口巡检告警-"), "jobId": fx.jobID, "eventTypes": []any{"failed", "timed_out"},
		"channel": opsJobAlertChannelInbox, "receivers": []any{opsTenantAdmin}, "cooldownSeconds": opsJobCooldownSeconds, "enabled": true}
}

// opsJobLoggedExecution 是测试数据里一条有日志的执行：日志只能由 Agent 上报，巡检触发的执行没有日志，
// 读日志的接口要用它才会走到按游标取日志行的查询。
func opsJobLoggedExecution(c *caseCtx) string {
	return c.value("SELECT execution_id FROM shared.job_log_chunk WHERE tenant_id = $1 ORDER BY id LIMIT 1", testTenant)
}

func init() {
	registerCases(map[string]caseFunc{
		"GET /admin/job-center/jobs/preview-cron": func(c *caseCtx, req *request) {
			req.query["cronExpression"] = "0 */10 * * * *"
			if c.variant == variantFull {
				req.query["timezone"] = "Asia/Shanghai"
			}
		},
		"POST /admin/job-center/jobs/match-agents": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			req.body = map[string]any{"environmentId": fx.envID, "handlerType": "http"}
			if c.variant == variantFull {
				req.body["agentSelector"] = map[string]string{"region": "test"}
			}
		},
		"GET /admin/job-center/executions/detail": func(c *caseCtx, req *request) {
			req.query["id"] = opsJobFixtureOf(c).executionID
		},
		// 只填必填项时读巡检触发的执行；带游标时读测试数据里有日志的执行，游标是日志序号 1（base64url）。
		"GET /admin/job-center/executions/logs": func(c *caseCtx, req *request) {
			req.query["executionId"] = opsJobFixtureOf(c).executionID
			if c.variant == variantFull {
				req.query["executionId"] = opsJobLoggedExecution(c)
				req.query["cursor"] = base64.RawURLEncoding.EncodeToString([]byte("1"))
			}
		},
		"GET /admin/job-center/executions/logs/stream": func(c *caseCtx, req *request) {
			req.query["executionId"] = opsJobFixtureOf(c).executionID
		},
		"GET /admin/job-center/executions/shard-attempts": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			req.query["executionId"], req.query["shardId"] = fx.executionID, fx.shard
		},
		"GET /admin/job-center/executions/shard-result": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			req.query["executionId"], req.query["shardId"] = fx.executionID, fx.shard
		},
		// 编辑巡检任务（编码不变），另建一个新编码的任务。
		"POST /admin/job-center/jobs/create": writeJobcenterJobCase,
		"POST /admin/job-center/jobs/update": writeJobcenterJobCase,
		"POST /admin/job-center/jobs/trigger": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			opsJobRunnable(c, fx)
			req.body = map[string]any{"id": fx.jobID, "requestId": opsUnique("apisweep-trigger-")}
		},
		// 重试只接受失败、超时、取消的执行：触发一次再取消，然后重试（重试出的新执行在取消接口的用例里取消）。
		"POST /admin/job-center/executions/retry": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			id := opsJobTrigger(c, fx)
			opsJobCancel(c, id)
			req.body = map[string]any{"id": id, "reason": opsJobReason}
		},
		// 取消巡检任务还在排队的执行：多出来的先取消，最后一条用本接口取消；没有排队的就先触发一次。
		"POST /admin/job-center/executions/cancel": func(c *caseCtx, req *request) {
			fx := opsJobFixtureOf(c)
			queued := opsJobQueuedExecutions(c, fx)
			if len(queued) == 0 {
				queued = []string{opsJobTrigger(c, fx)}
			}
			for _, id := range queued[1:] {
				opsJobCancel(c, id)
			}
			req.body = map[string]any{"id": queued[0], "reason": opsJobReason}
		},
		// 编辑巡检刚建的告警规则，另建一条。
		"POST /admin/job-center/alert-rules/create": writeJobcenterAlertruleCase,
		"POST /admin/job-center/alert-rules/update": writeJobcenterAlertruleCase,
	})
}

func writeJobcenterAlertruleCase(c *caseCtx, req *request) {
	fx := opsJobFixtureOf(c)
	req.body = opsJobAlertRuleBody(fx)
	if c.variant == variantUpdate {
		created := opsJobAlertRuleBody(fx)
		req.body = maps.Clone(created)
		req.body["id"] = opsID(opsTenant(c, "POST /admin/job-center/alert-rules/create", nil, created))
	}
}

func writeJobcenterJobCase(c *caseCtx, req *request) {
	fx := opsJobFixtureOf(c)
	if c.variant == variantUpdate {
		req.body = opsJobBody(fx, fx.jobID)
		return
	}
	created := *fx
	created.jobCode = opsUnique("apisweep_job_")
	req.body = opsJobBody(&created, "")
}
