package exporttask

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/model/entity"
	"vogo/internal/security/safelog"
	notificationservice "vogo/internal/service/notification"
)

// exportTypeNames 是站内信里显示的导出数据名称。
var exportTypeNames = map[string]string{"user": "用户", "member": "会员", "oper_log": "操作日志", "login_log": "登录日志"}

type exportOutcome struct {
	Succeeded     bool
	RowCount      int
	RetentionDays int
	Error         string
}

func exportNoticeKey(id int64) string {
	return "export:" + strconv.FormatInt(id, 10)
}

// notifyExportFinished 给提交人发站内信；通知失败只记日志，不影响导出结果。
func notifyExportFinished(ctx context.Context, task entity.SysExportTask, outcome exportOutcome) {
	name := exportTypeNames[task.ExportType]
	if name == "" {
		name = task.ExportType
	}
	title := "导出完成：" + name
	content := fmt.Sprintf("共 %d 行，可在「导出任务」中下载，文件保留 %d 天。", outcome.RowCount, outcome.RetentionDays)
	if !outcome.Succeeded {
		title = "导出失败：" + name
		content = "失败原因：" + outcome.Error + "。可在「导出任务」中重试。"
	}
	if err := notificationservice.Notice().RecordSystemInbox(ctx, task.TenantId, "task", exportNoticeKey(task.Id), task.CreatedBy, title, content); err != nil {
		g.Log().Warningf(ctx, "发送导出完成通知失败 task=%d error=%s", task.Id, safelog.DiagnosticError(err))
	}
}
