package monitor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/model/entity"
)

// 写进表里的系统文字存编码和参数：同一条记录按查看人的语言分别读出中文、英文。
func storedInBothLanguages(t *testing.T, key string, params i18n.Params) (zh, en string) {
	t.Helper()
	raw := i18n.ParamsJSON(params).MustToJsonString()
	zh = i18n.Stored(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.ZhCN)}), key, raw)
	en = i18n.Stored(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)}), key, raw)
	return zh, en
}

func TestMonitorAlertSummaryIsRenderedForTheViewer(t *testing.T) {
	rule := entity.MonitorAlertRule{Metric: "host.cpu_percent", Comparator: ">=", Threshold: 80}
	key, params := monitorAlertSummary(rule, monitorAlertObservation{Value: 91.23456}, false)
	zh, en := storedInBothLanguages(t, key, params)
	if zh != "主机 CPU 使用率（%） >= 80.0000，当前值 91.2346" || en != "Host CPU usage (%) >= 80.0000, current value 91.2346" {
		t.Fatalf("new incident summary zh=%q en=%q", zh, en)
	}
	key, params = monitorAlertSummary(rule, monitorAlertObservation{Value: 95}, true)
	zh, en = storedInBothLanguages(t, key, params)
	if zh != "主机 CPU 使用率（%） 当前值 95.0000" || en != "Host CPU usage (%) current value 95.0000" {
		t.Fatalf("repeated incident summary zh=%q en=%q", zh, en)
	}
}

// 按节点取值的指标写明是哪个节点超了阈值：十台 Server 里一台 CPU 超了，运维要能直接看出是哪台，不用去大盘逐个翻。
func TestMonitorAlertSummaryNamesTheNodeThatCrossedTheThreshold(t *testing.T) {
	rule := entity.MonitorAlertRule{Metric: "host.cpu_percent", Comparator: ">=", Threshold: 80}
	key, params := monitorAlertSummary(rule, monitorAlertObservation{InstanceId: "server-b", Value: 97}, false)
	zh, en := storedInBothLanguages(t, key, params)
	if zh != "主机 CPU 使用率（%） >= 80.0000，节点 server-b 当前值 97.0000" || en != "Host CPU usage (%) >= 80.0000, node server-b current value 97.0000" {
		t.Fatalf("new incident summary zh=%q en=%q", zh, en)
	}
	key, params = monitorAlertSummary(rule, monitorAlertObservation{InstanceId: "server-c", Value: 99}, true)
	zh, en = storedInBothLanguages(t, key, params)
	if zh != "主机 CPU 使用率（%） 节点 server-c 当前值 99.0000" || en != "Host CPU usage (%) node server-c current value 99.0000" {
		t.Fatalf("repeated incident summary zh=%q en=%q", zh, en)
	}
}

// 站内信存编码，正文是事件摘要；邮件、Webhook 按默认语言（中文）发出同一段文字。
func TestMonitorAlertNoticeStoresKeysAndSendsDefaultLanguageOutside(t *testing.T) {
	key, params := monitorAlertSummary(entity.MonitorAlertRule{Metric: "redis.available", Comparator: "=", Threshold: 0}, monitorAlertObservation{}, false)
	incident := entity.MonitorAlertIncident{Summary: key, TextParams: i18n.ParamsJSON(params)}
	text := monitorAlertText(incident)
	zh, en := storedInBothLanguages(t, text.ContentKey, text.Params)
	if zh != "Redis 可用（1 可用 / 0 不可用） = 0.0000，当前值 0.0000" || en != "Redis available (1 yes / 0 no) = 0.0000, current value 0.0000" {
		t.Fatalf("inbox content zh=%q en=%q", zh, en)
	}
	if zh, en := storedInBothLanguages(t, text.TitleKey, text.Params); zh != "[Vogo] 系统监控告警" || en != "[Vogo] System monitoring alert" {
		t.Fatalf("inbox title zh=%q en=%q", zh, en)
	}
	subject, content := outboundMonitorText(text)
	if subject != "[Vogo] 系统监控告警" || content != "Redis 可用（1 可用 / 0 不可用） = 0.0000，当前值 0.0000" {
		t.Fatalf("email subject=%q content=%q", subject, content)
	}
	if subject, content := outboundMonitorText(monitorTestText()); subject != "[Vogo] 系统监控测试通知" || content == "" {
		t.Fatalf("test email subject=%q content=%q", subject, content)
	}
}

func TestMonitorDeliveryErrorStoresKeysAndRedactedRawText(t *testing.T) {
	if got := monitorDeliveryError(nil); got.Key != "" {
		t.Fatalf("no error stored %+v", got)
	}
	coded := monitorDeliveryError(inputerror.Internal("monitor.inbox_receiver_invalid"))
	if zh, en := storedInBothLanguages(t, coded.Key, coded.Params); zh != "站内信接收人无效" || en != "The in-app message receiver is invalid." {
		t.Fatalf("coded delivery error zh=%q en=%q", zh, en)
	}
	raw := monitorDeliveryError(errors.New("smtp: 550 mailbox unavailable token=secret"))
	if zh, en := storedInBothLanguages(t, raw.Key, raw.Params); raw.Key != safelog.RawTextKey || zh != en || zh == "" || strings.Contains(zh, "secret") {
		t.Fatalf("raw delivery error %+v rendered %q / %q", raw, zh, en)
	}
	database := monitorDeliveryError(gerror.WrapCode(gcode.CodeDbOperationError, errors.New("pq: timeout"), "SELECT 1"))
	if database.Key != safelog.DatabaseErrorKey {
		t.Fatalf("database delivery error %+v", database)
	}
}

// 采集说明存编码列表，中文用「；」、英文用「; 」连接。
func TestMonitorSampleIssuesAreStoredAsKeys(t *testing.T) {
	if key, params := monitorIssues(nil); key != "" || params != nil {
		t.Fatalf("complete sample stored %q %v", key, params)
	}
	key, params := monitorIssues(i18n.List{i18n.M("monitor.cpu_unavailable"), i18n.M("monitor.process_unavailable")})
	zh, en := storedInBothLanguages(t, key, params)
	if zh != "CPU 信息不可用；进程信息不可用" || en != "CPU information is unavailable.; Process information is unavailable." {
		t.Fatalf("sample message zh=%q en=%q", zh, en)
	}
}
