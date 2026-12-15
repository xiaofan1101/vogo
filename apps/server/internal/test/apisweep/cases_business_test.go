package apisweep

import (
	"fmt"
	"strconv"
	"time"
)

// 业务模块的用例：会员、监控告警、平台商务、流程中心、代码生成、日志外发、续费、平台备份、通知中心、站内通知、
// 导出任务、数据导出、短信、平台租户。这些接口大多是状态机（已支付的订单不能再收款、只能重试失败的任务），
// 用例先用真实接口新建一条处于正确状态的数据再操作它，不改测试数据里被别处用到的行。

const (
	// bizOrderUnitCents 是巡检建单的单价（分）：不为 0，收款后才有可退款、可开票的金额。
	bizOrderUnitCents = 10000
	// bizRefundCents 是巡检退款的金额（分），小于订单金额。
	bizRefundCents = 1000
	// bizRenewalMonths 是建单、申请续费的月数（申请续费只接受 1、3、6、12）。
	bizRenewalMonths = 1
	// bizTenantGraceDays 是巡检新建临时租户的宽限天数（接口默认值）。
	bizTenantGraceDays = 7
	// bizStatusEnabled、bizStatusDisabled 是各模块通用的启用、停用状态值。
	bizStatusEnabled  = 1
	bizStatusDisabled = 2
	// bizListPageSize 是用例查列表时取的条数：只要找到一行能用的。
	bizListPageSize = 20
	// bizWorkerWait、bizWorkerPoll 是等后台任务（人工备份、数据导出）跑完的上限和轮询间隔。
	bizWorkerWait = 90 * time.Second
	bizWorkerPoll = 200 * time.Millisecond
)

// bizTenantAdminText 是测试租户管理员的编号文字：站内信接收人、流程审批人按字符串传。
var bizTenantAdminText = strconv.FormatInt(tenantAdminID, 10)

// ---- 公共小工具 ----

// bizDataOf 返回响应 data 里的对象；不是对象时返回空表，调用方按字段取不到值处理。
func bizDataOf(res response) map[string]any {
	if m, ok := res.Data.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// bizItemsOf 返回列表响应 data.items 里的行。
func bizItemsOf(res response) []map[string]any {
	list, _ := bizDataOf(res)["items"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// bizFirstField 返回列表第一行里 key 字段的值，没有行时返回空字符串。
func bizFirstField(res response, key string) string {
	for _, item := range bizItemsOf(res) {
		if v := bizText(item[key]); v != "" {
			return v
		}
	}
	return ""
}

func bizText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// bizSeq 返回本轮巡检里不重复的序号，名称、编码、凭证号拼上它避免撞唯一约束。
func bizSeq() int64 { return uniqueSeq.Add(1) }

// bizRequestKey 是幂等标识：字母、数字和短横线，长度在 16～32 之间，满足退款、积分、短信、流程各自的格式。
func bizRequestKey() string {
	return fmt.Sprintf("apisweep-%d-%d", time.Now().Unix(), bizSeq())
}

func bizPageQuery(extra map[string]any) map[string]any {
	q := map[string]any{"page": 1, "pageSize": bizListPageSize}
	for k, v := range extra {
		q[k] = v
	}
	return q
}

// bizWaitUntil 每隔 bizWorkerPoll 检查一次，done 为真或超过 bizWorkerWait 时返回 done 的最后结果。
func bizWaitUntil(done func() bool) bool {
	deadline := time.Now().Add(bizWorkerWait)
	for time.Now().Before(deadline) {
		if done() {
			return true
		}
		time.Sleep(bizWorkerPoll)
	}
	return done()
}
