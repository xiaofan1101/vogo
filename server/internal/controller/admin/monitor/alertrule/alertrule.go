package alertrule

import (
	"github.com/gogf/gf/v2/util/gconv"

	alertrulev1 "vogo/api/admin/monitor/alertrule/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapMonitorAlertRule(item model.MonitorAlertRuleItem) alertrulev1.MonitorAlertRuleItem {
	return alertrulev1.MonitorAlertRuleItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Metric: item.Metric, Comparator: item.Comparator,
		Threshold: item.Threshold, WindowMinutes: item.WindowMinutes, ConsecutiveHits: item.ConsecutiveHits,
		CooldownSeconds: item.CooldownSeconds, Channels: item.Channels, Receivers: item.Receivers,
		BotIds: gconv.Strings(item.BotIds), BotUserIds: gconv.Strings(item.BotUserIds),
		SilencedUntil: item.SilencedUntil, Status: item.Status, Remark: item.Remark}
}
