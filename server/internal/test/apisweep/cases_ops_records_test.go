package apisweep

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"strconv"
	"time"

	"vogo/internal/library/diagnostics"
	"vogo/internal/library/envelope"
	"vogo/internal/service/agentmanager"
	"vogo/internal/service/jobcenter"
	"vogo/utility/snowflake"
)

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/agent-manager/nodes/approve": caseApproveNode,
		"GET /admin/agent-manager/profiling/analysis": func(c *caseCtx, req *request) {
			req.query = map[string]any{"id": completedAgentProfile(c), "profileType": opsHeapProfile, "sampleIndex": -1}
		},
		"GET /admin/agent-manager/profiling/download": func(c *caseCtx, req *request) {
			req.query = map[string]any{"id": completedAgentProfile(c)}
		},
		"GET /admin/agent-manager/connections": func(c *caseCtx, req *request) {
			nodes := opsItems(opsTenant(c, "GET /admin/agent-manager/nodes", map[string]any{"page": 1, "pageSize": 1}, nil))
			req.query = map[string]any{"nodeIds": []any{opsText(nodes[0]["id"])}}
		},
		"GET /admin/agent-manager/nodes/resources": func(c *caseCtx, req *request) {
			samples := opsItems(opsTenant(c, "GET /admin/agent-manager/diagnostics", map[string]any{"page": 1, "pageSize": 1}, nil))
			req.query = map[string]any{"id": opsText(samples[0]["nodeId"])}
		},
		"GET /admin/job-center/executions/running": func(c *caseCtx, req *request) {
			nodes := opsItems(opsTenant(c, "GET /admin/agent-manager/nodes", map[string]any{"page": 1, "pageSize": 1}, nil))
			req.query = map[string]any{"nodeId": opsText(nodes[0]["id"])}
		},
		"GET /admin/agent-manager/diagnostics/analysis": func(c *caseCtx, req *request) {
			samples := opsItems(opsTenant(c, "GET /admin/agent-manager/diagnostics", map[string]any{"page": 1, "pageSize": 1}, nil))
			req.query = map[string]any{"nodeId": opsText(samples[0]["nodeId"])}
		},
		"POST /admin/job-center/alert-events/retry":  caseAlertEvent,
		"POST /admin/job-center/alert-events/cancel": caseAlertEvent,
	})
}

// 无票据接入走正式签发流程，得到有证书和定位记录的待审核节点。
func caseApproveNode(c *caseCtx, req *request) {
	t := c.s.t
	code := opsUnique("sweep-enroll-")
	env := c.mustCall("POST /admin/agent-manager/environments/create", c.env().tenant, request{body: map[string]any{"code": code, "name": "巡检待审核节点", "enabled": true}})
	id := dataString(env, "id")
	configs := c.mustCall("GET /admin/agent-manager/configurations", c.env().tenant, request{query: map[string]any{"environmentId": id}})
	ca, _ := opsAgentCreateCA(c, id, true)
	c.mustCall("POST /admin/agent-manager/configurations/update", c.env().tenant, request{body: map[string]any{
		"id": firstItem(configs, "items")["id"], "environmentId": id, "agentType": opsAgentTypeTask,
		"certificateAuthorityId": ca, "certificateValidityDays": opsAgentValidityDays, "enabled": true}})
	agent := opsUnique("enroll-")
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: agent}}, key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = agentmanager.Default().EnrollAgent(t.Context(), "", testTenant, code, opsUnique("machine-"), opsAgentTypeTask, agent, agentmanager.EnrollmentRequest{
		Name: agent, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))})
	if err != nil {
		t.Fatal(err)
	}
	node := c.value("SELECT id FROM shared.agent_node WHERE tenant_id=$1 AND runtime_environment_id=$2 AND agent_id=$3 AND status='pending'", testTenant, id, agent)
	if node == "" {
		t.Fatal("Agent 接入后缺少待审核节点")
	}
	req.body = map[string]any{"id": node}
}

var sweepAgentCaptures perSweep[string]

// 以测试进程的堆快照模拟 Agent 回传，经过正式的分片和摘要校验。解析、下载复用同一份采集。
func completedAgentProfile(c *caseCtx) string {
	return *sweepAgentCaptures.get(c, func() *string {
		t := c.s.t
		ctx := t.Context()
		id := strconv.FormatInt(snowflake.GenID(), 10)
		record := diagnostics.Record{ID: id, TenantID: testTenant, TargetType: diagnostics.TargetAgent, TargetID: opsAgentOnlineTarget(c), TargetName: "巡检采集",
			ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileHeap}, Status: diagnostics.StatusCollecting, CreatedBy: tenantAdminID, Deadline: time.Now().Add(time.Minute)}
		if record.TargetID == "" {
			t.Fatal("没有可用的 Agent 采集目标")
		}
		store := diagnostics.DefaultStore
		if err := store.Create(ctx, record); err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		if err := diagnostics.CollectBundle(ctx, record.ProfileTypes, 0, &data); err != nil {
			t.Fatal(err)
		}
		size := int64(data.Len())
		digest := sha256.Sum256(data.Bytes())
		for seq := 0; data.Len() > 0; seq++ {
			if err := store.AppendChunk(ctx, testTenant, id, seq, data.Next(64<<10)); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.FinishUpload(ctx, testTenant, id, size, hex.EncodeToString(digest[:])); err != nil {
			t.Fatal(err)
		}
		return &id
	})
}

// 只补调度器通常产生的投递状态。执行、启用的规则、接收人密文和指纹都来自本轮数据。
func caseAlertEvent(c *caseCtx, req *request) {
	t := c.s.t
	ctx := t.Context()
	fx := opsJobFixtureOf(c)
	rule := c.mustCall("POST /admin/job-center/alert-rules/create", c.env().tenant, request{body: opsJobAlertRuleBody(fx)})
	ruleID, err := strconv.ParseInt(dataString(rule, "id"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	id := snowflake.GenID()
	receiver, err := envelope.EncryptText(ctx, testTenant, id, jobcenter.PurposeAlertEventReceiver, opsTenantAdmin)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := jobcenter.AlertReceiverFingerprint(ctx, testTenant, ruleID, opsJobAlertChannelInbox, opsTenantAdmin)
	if err != nil {
		t.Fatal(err)
	}
	status := "queued"
	if c.op.verb() == "retry" {
		status = "failed"
	}
	_, err = c.env().db.ExecContext(ctx, `INSERT INTO shared.job_alert_event
 (id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload)
 VALUES($1,$2,$3,$4,$5,'failed',$6,$7,$8,$9,jsonb_build_object('receiverFingerprint',$10::text))`,
		id, testTenant, ruleID, fx.jobID, fx.executionID, opsJobAlertChannelInbox, receiver, opsUnique("sweep-alert-"), status, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	req.body = map[string]any{"ids": []int64{id}}
}
