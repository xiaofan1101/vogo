package monitor

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

func repeatedReceivers(value string, count int) []string {
	receivers := make([]string, count)
	for index := range receivers {
		receivers[index] = value
	}
	return receivers
}

// 告警规则的渠道、接收人和筛选条件在入口限长：接收人最多 20 个、每个不超过 2048 个字符，与任务中心告警规则一致。
func TestAlertRuleRequestsBoundTargetsAndFilters(t *testing.T) {
	ctx := context.Background()
	webhook := "https://example.com/" + strings.Repeat("p", 2048-len("https://example.com/"))
	valid := AlertRuleSaveReq{
		Name: "规则", Metric: "host.cpu_percent", Comparator: ">=", WindowMinutes: 5, ConsecutiveHits: 1, CooldownSeconds: 60,
		Channels: []string{"inbox", "email", "webhook"}, Receivers: repeatedReceivers(webhook, 20), Status: 1,
	}
	if err := gvalid.New().Data(valid).Run(ctx); err != nil {
		t.Fatalf("alert rule at every limit rejected: %v", err)
	}
	if err := gvalid.New().Data(AlertChannelTestReq{Channel: "webhook", Receiver: webhook}).Run(ctx); err != nil {
		t.Fatalf("a receiver that can be saved must also be testable: %v", err)
	}
	for name, mutate := range map[string]func(*AlertRuleSaveReq){
		"channel count":   func(req *AlertRuleSaveReq) { req.Channels = []string{"inbox", "email", "webhook", "inbox"} },
		"cooldown":        func(req *AlertRuleSaveReq) { req.CooldownSeconds = 59 },
		"channel length":  func(req *AlertRuleSaveReq) { req.Channels = []string{strings.Repeat("c", 17)} },
		"receiver count":  func(req *AlertRuleSaveReq) { req.Receivers = repeatedReceivers("1", 21) },
		"receiver length": func(req *AlertRuleSaveReq) { req.Receivers = []string{webhook + "x"} },
		"metric":          func(req *AlertRuleSaveReq) { req.Metric = strings.Repeat("m", 65) },
		"comparator":      func(req *AlertRuleSaveReq) { req.Comparator = strings.Repeat(">", 9) },
		"silenced until":  func(req *AlertRuleSaveReq) { req.SilencedUntil = strings.Repeat("9", 41) },
	} {
		req := valid
		mutate(&req)
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit must be rejected", name)
		}
	}
	ids := make([]int64, 101)
	for index := range ids {
		ids[index] = int64(index + 1)
	}
	for name, req := range map[string]any{
		"rule ids":      AlertRuleDeleteReq{Ids: ids},
		"login log ids": LoginLogDeleteReq{Ids: ids},
		"oper log ids":  OperLogDeleteReq{Ids: ids},
		"cron ids":      CronDeleteReq{Ids: ids},
		"cron preview":  CronPreviewReq{Expression: strings.Repeat("*", 65)},
		"oper log time": OperLogListReq{Page: 1, PageSize: 10, BeginTime: strings.Repeat("2", 41)},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit must be rejected", name)
		}
	}
}
