package exporttask

import (
	"context"
	"maps"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/internal/model/entity"
	notificationservice "vogo/internal/service/notification"
	notificationinbox "vogo/internal/service/notification/inbox"
)

// exportTypeNameKeys 是站内信和业务队列里显示的导出数据名称的编码，读出时按查看人的语言翻译。
var exportTypeNameKeys = map[string]string{
	"tenant":           "menu.seed.TenantList",
	"tenant_package":   "menu.seed.TenantPackage",
	"order":            "menu.seed.TenantCommerce",
	"payment":          "export.type_name_payment",
	"refund":           "export.type_name_refund",
	"invoice":          "menu.seed.TenantCommerceInvoice",
	"contract":         "menu.seed.TenantCommerceContract",
	"balance_log":      "menu.seed.TenantMemberBalanceLog",
	"points_log":       "menu.seed.TenantMemberPointsLog",
	"checkin":          "menu.seed.TenantMemberCheckin",
	"member_login_log": "menu.seed.TenantMemberLoginLog",
	"member_group":     "menu.seed.TenantMemberGroup",
	"member_level":     "menu.seed.TenantMemberLevel",
	"member_notice":    "menu.seed.TenantMemberNotice",
	"sms_log":          "menu.seed.SmsLog",
	"cron_log":         "menu.seed.CronManagement",
	"alert_incident":   "menu.seed.MonitorAlertIncident",
	"role":             "menu.seed.RoleManagement",
	"post":             "menu.seed.PostManagement",
	"dict_type":        "export.type_name_dict_type",
	"dict_data":        "export.type_name_dict_data",
	"article":          "menu.seed.CmsArticle",
	"document":         "menu.seed.CmsDocument",
	"notice":           "menu.seed.NoticeManagement",
	"attachment":       "menu.seed.AttachmentManagement",
	"job":              "menu.seed.JobCenterJobs",
	"execution":        "menu.seed.JobCenterExecutions",
	"alert_event":      "menu.seed.JobCenterAlerts",
	"delivery":         "menu.seed.NotificationDeliveryCenter",
	"employee":         "menu.seed.DeptManagement",
	"user":             "export.type_name_user",
	"member":           "export.type_name_member",
	"oper_log":         "export.type_name_oper_log",
	"login_log":        "export.type_name_login_log",
}

// TypeNameKeys 返回导出类型到名称编码的对照；没登记的类型（如生成的列表）没有名称，显示类型本身。
func TypeNameKeys() map[string]string { return maps.Clone(exportTypeNameKeys) }

type exportOutcome struct {
	Succeeded     bool
	RowCount      int
	RetentionDays int
	// Reason 是失败原因，与导出任务里存的编码和参数相同。
	Reason i18n.Message
}

// exportNoticeKey 按每次执行去重：重试会让同一任务再次执行，执行开始时间区分不同的执行。
func exportNoticeKey(task entity.SysExportTask) string {
	key := "export:" + strconv.FormatInt(task.Id, 10)
	if task.StartedAt != nil {
		key += ":" + strconv.FormatInt(task.StartedAt.UnixNano(), 10)
	}
	return key
}

// exportTypeName 返回导出数据名称：已知类型用编码，未知类型显示原类型。
func exportTypeName(exportType string) any {
	if key, ok := exportTypeNameKeys[exportType]; ok {
		return i18n.M(key)
	}
	return exportType
}

// exportNoticeText 生成导出完成或失败站内信的编码和参数；失败原因作为嵌套参数，读出时按查看人的语言一并翻译。
func exportNoticeText(task entity.SysExportTask, outcome exportOutcome) notificationinbox.SystemText {
	name := exportTypeName(task.ExportType)
	if !outcome.Succeeded {
		return notificationinbox.SystemText{TitleKey: "export.inbox_failed_title", ContentKey: "export.inbox_failed_content",
			Params: i18n.Params{"name": name, "reason": outcome.Reason}}
	}
	return notificationinbox.SystemText{TitleKey: "export.inbox_succeeded_title", ContentKey: "export.inbox_succeeded_content",
		Params: i18n.Params{"name": name, "rows": outcome.RowCount, "days": outcome.RetentionDays}}
}

// notifyExportFinished 给提交人发站内信；通知失败只记日志，不影响导出结果。
func notifyExportFinished(ctx context.Context, task entity.SysExportTask, outcome exportOutcome) {
	if err := noticeSvc.RecordSystemInbox(ctx, task.TenantId, "task", exportNoticeKey(task), task.CreatedBy, exportNoticeText(task, outcome)); err != nil {
		g.Log().Warningf(ctx, "发送导出完成通知失败 task=%d error=%s", task.Id, safelog.DiagnosticError(err))
	}
}

var noticeSvc = notificationservice.NewNoticeService()
