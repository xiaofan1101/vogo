package exporttask

import (
	"context"
	"errors"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/entity"
)

// storedNoticeText 模拟站内信写进 title、content、text_params 三列再按指定语言读出。
func storedNoticeText(task entity.SysExportTask, outcome exportOutcome, lang i18n.Lang) (string, string) {
	text := exportNoticeText(task, outcome)
	params := i18n.DecodeParams(i18n.ParamsJSON(text.Params).MustToJsonString())
	return i18n.Text(lang, text.TitleKey, params), i18n.Text(lang, text.ContentKey, params)
}

// 导出完成、失败的站内信存编码和参数，同一条记录按中文、英文读出各是什么；失败原因是导出任务里存的编码和参数。
func TestExportNoticeRendersInTheViewersLanguage(t *testing.T) {
	task := entity.SysExportTask{ExportType: "user"}
	failed := exportOutcome{Reason: exportFailureReason(context.Background(), task, inputerror.Invalid("export.too_many_rows"))}
	succeeded := exportOutcome{Succeeded: true, RowCount: 3, RetentionDays: 7}
	for _, test := range []struct {
		outcome        exportOutcome
		lang           i18n.Lang
		title, content string
	}{
		{succeeded, i18n.ZhCN, "导出完成：用户", "共 3 行，可在「导出任务」中下载，文件保留 7 天。"},
		{succeeded, i18n.EnUS, "Export completed: Users", "3 rows were exported. You can download the file from Export Tasks for 7 days."},
		{failed, i18n.ZhCN, "导出失败：用户", "失败原因：导出数据超过 50000 行，请缩小查询范围。可在「导出任务」中重试。"},
		{failed, i18n.EnUS, "Export failed: Users", "You can retry it from Export Tasks. Reason: The export exceeds 50000 rows. Narrow the query."},
	} {
		title, content := storedNoticeText(task, test.outcome, test.lang)
		if title != test.title || content != test.content {
			t.Fatalf("%s notice = %q / %q, want %q / %q", test.lang, title, content, test.title, test.content)
		}
	}
	if title, _ := storedNoticeText(entity.SysExportTask{ExportType: "custom"}, succeeded, i18n.EnUS); title != "Export completed: custom" {
		t.Fatalf("unknown export types are shown as they are, got %q", title)
	}
}

// 内部错误（数据库、文件系统等）不把细节写进导出任务，原因改为通用提示。
func TestExportFailureReasonHidesInternalErrors(t *testing.T) {
	reason := exportFailureReason(context.Background(), entity.SysExportTask{}, errors.New("pq: syntax error at SELECT secret FROM admin_user"))
	if reason.Key != "export.failed_retry_later" || len(reason.Params) != 0 {
		t.Fatalf("internal errors must be saved as the generic reason, got %+v", reason)
	}
	if got := i18n.Text(i18n.EnUS, reason.Key, reason.Params); got != "The export failed. Try again later, and contact your administrator if it keeps failing." {
		t.Fatalf("generic reason = %q", got)
	}
}
