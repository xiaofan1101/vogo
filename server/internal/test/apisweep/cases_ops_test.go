package apisweep

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// 运维类模块的用例：任务中心、Agent 管理（含平台侧运行环境）、性能剖析、Server中心、业务队列。
// 前置数据尽量用真实接口建出来（巡检自己的一套任务、运行环境、CA），删除类接口删的也是巡检刚建的那条；
// 各模块的用例分在 cases_ops_<模块>_test.go，这里放共用的取值、调用小函数和一轮巡检里建好的前置数据。

// opsState 是一轮巡检里运维类用例建好的前置数据，按 sweep 分开，同一轮里各用例共用。
type opsState struct {
	jc      *opsJobFixture
	am      *opsAgentFixture
	profile string // Server 性能剖析：巡检采集的一次堆内存快照编号
}

var (
	opsStatesMu sync.Mutex
	opsStates   = map[*sweep]*opsState{}
)

func opsStateOf(c *caseCtx) *opsState {
	opsStatesMu.Lock()
	defer opsStatesMu.Unlock()
	st := opsStates[c.s]
	if st == nil {
		st = &opsState{}
		opsStates[c.s] = st
	}
	return st
}

// opsTenant、opsPlatform 用测试租户管理员、平台管理员调另一个接口。前置步骤失败时不中断：本接口照常发出请求，
// 报告里能同时看到前置步骤（helper）和本接口各自的错误。
func opsTenant(c *caseCtx, key string, query, body map[string]any) response {
	return c.call(key, c.env().tenant, request{query: query, body: body})
}

func opsPlatform(c *caseCtx, key string, query, body map[string]any) response {
	return c.call(key, c.env().platform, request{query: query, body: body})
}

// opsData 取响应里的 data 对象；不是对象（失败、空响应）时返回空表。
func opsData(res response) map[string]any {
	if data, ok := res.Data.(map[string]any); ok {
		return data
	}
	return map[string]any{}
}

// opsList 把 JSON 数组里的对象挑出来。
func opsList(v any) []map[string]any {
	raw, _ := v.([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// opsItems 取列表接口响应里的 items。
func opsItems(res response) []map[string]any {
	return opsList(opsData(res)["items"])
}

// opsText 把编号、数字转成字符串：编号超过 2^53，请求里一律按字符串传，后端按 int64 解析。
func opsText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	}
	return fmt.Sprint(v)
}

// opsID 取保存类接口返回的 data.id。
func opsID(res response) string {
	return opsText(opsData(res)["id"])
}

// opsUnique 生成本轮唯一的编码后缀（巡检会建很多同类记录，编码、名称要唯一）。
func opsUnique(prefix string) string {
	return prefix + strconv.FormatInt(uniqueSeq.Add(1), 10)
}

// opsTenantAdmin 是测试租户管理员的编号：站内信告警的接收人要填本租户启用的后台用户。
var opsTenantAdmin = strconv.FormatInt(tenantAdminID, 10)

// opsPollInterval、opsPollTimeout 是等后台任务（性能剖析采集等）完成时查询状态的间隔和最长等待时间。
const (
	opsPollInterval = 500 * time.Millisecond
	opsPollTimeout  = 30 * time.Second
)

// opsWait 等到 done 返回 true 或超过 opsPollTimeout；返回最后一次的结果。
func opsWait(done func() bool) bool {
	return opsWaitFor(opsPollTimeout, done)
}

// opsWaitFor 每隔 opsPollInterval 调一次 done，直到它返回 true 或超过 timeout；返回最后一次的结果。
func opsWaitFor(timeout time.Duration, done func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if done() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(opsPollInterval)
	}
}

func init() {
	registerCases(map[string]caseFunc{
		// 业务队列：重试测试数据里失败的附件清理项（无主文件，可以重试），取消失败的监控告警投递（失败的投递仍会自动重试，可以取消）。
		"POST /admin/queue/retry": func(c *caseCtx, req *request) {
			id := opsQueueItem(c, "attachment_delete", "failed", "canRetry")
			req.body = map[string]any{"queue": "attachment_delete", "ids": []any{id}}
		},
		"POST /admin/queue/cancel": func(c *caseCtx, req *request) {
			id := opsQueueItem(c, "monitor_alert_delivery", "failed", "canCancel")
			req.body = map[string]any{"queue": "monitor_alert_delivery", "ids": []any{id}}
		},
		// 巡检进程没有领 Server 节点租约，在线节点为空；all 为 true 时补齐全部在线节点，没有要补的就是成功，
		// 仍会校验操作人密码、读加密配置和节点表。
		"POST /admin/server-center/nodes/sync-master-keys": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"password": sweepPassword, "all": true}
		},
		// 巡检进程没有登记节点：临时登记一台已离线的，不影响同步主密钥的用例。
		"GET /admin/server-center/nodes/metrics": func(c *caseCtx, req *request) {
			req.query = map[string]any{"range": "24h"}
			withOfflineServerNode(c, req)
		},
		"GET /admin/server-center/nodes/running-tasks":        withOfflineServerNode,
		"POST /admin/server-center/encryption/history-remove": opsHistoryRemove,
	})
}

// withOfflineServerNode 临时登记一台已离线的 Server 节点供这次请求查询，查完删掉。
func withOfflineServerNode(c *caseCtx, req *request) {
	const instance = "apisweep-node"
	db := c.env().db
	if _, err := db.Exec("INSERT INTO public.server_node (node_id, instance_id, hostname, lease_until) VALUES (1010, $1, $1, NOW() - interval '1 minute')", instance); err != nil {
		panic("apisweep: " + err.Error())
	}
	if req.query == nil {
		req.query = map[string]any{}
	}
	req.query["nodeId"], req.query["instanceId"] = 1010, instance
	req.after = func() { _, _ = db.Exec("DELETE FROM public.server_node WHERE instance_id = $1", instance) }
}

// opsQueueItem 按队列和状态查业务队列，返回第一条 flag（canRetry、canCancel）为 true 的队列项编号。
func opsQueueItem(c *caseCtx, queue, status, flag string) string {
	res := opsTenant(c, "GET /admin/queue/list", map[string]any{"queue": queue, "status": status, "page": 1, "pageSize": 20}, nil)
	for _, item := range opsItems(res) {
		if item[flag] == true {
			return opsText(item["id"])
		}
	}
	return ""
}
