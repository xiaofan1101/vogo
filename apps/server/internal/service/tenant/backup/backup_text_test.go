package backup

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

var hanText = regexp.MustCompile(`\p{Han}`)

func viewerContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

func sampleDataExportSummary(lang i18n.Lang) dataExportSummary {
	return dataExportSummary{
		Language: lang, TenantId: "t_acme", TenantName: "星河|教育", ExportedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
		Tables: []dataExportTableSummary{{Name: "shared.admin_user", Rows: 2}},
		Attachments: dataExportAttachmentResult{Total: 3, Count: 1, Bytes: 2048, Issues: []dataExportAttachmentIssue{
			{Id: 7, Name: "lost.txt", Reason: "backup.export_attachment_missing"},
			{Id: 8, Name: "half.txt", Reason: "backup.export_attachment_interrupted"},
			{Id: 9, Name: "size.txt", Reason: "backup.export_attachment_size_mismatch"},
		}},
	}
}

// 导出包的说明文件按发起导出的人的语言生成：英文说明里只剩数据（租户名、文件名）是中文，结构和原因都是英文。
func TestDataExportReadmeFollowsTheExportLanguage(t *testing.T) {
	en := renderDataExportReadme(sampleDataExportSummary(i18n.EnUS))
	for _, want := range []string{"# Data export notes", "- Tenant: 星河｜教育 (t_acme)", "Exported at: 2026-12-05 08:00:00 (UTC)", "cannot be used for restoring",
		"| File | Rows |", "| `tables/shared.admin_user.json` | 2 |", "| `shared.admin_user` | `password` | Sign-in password hash |",
		"Attachments not deleted: 3. Exported in full: 1, 2.0 KB (2048 bytes) in total.",
		"| 7 | lost.txt | The file does not exist or cannot be read, so it was not exported. |"} {
		if !strings.Contains(en, want) {
			t.Fatalf("英文说明缺少 %q:\n%s", want, en)
		}
	}
	withoutData := strings.ReplaceAll(en, "星河｜教育", "")
	if hanText.MatchString(withoutData) {
		t.Fatalf("英文说明里不能有中文（数据除外）:\n%s", en)
	}
	zh := renderDataExportReadme(sampleDataExportSummary(i18n.ZhCN))
	for _, want := range []string{"# 数据导出说明", "- 租户：星河｜教育（t_acme）", "不能用于恢复", "| `shared.admin_user` | `password` | 登录密码哈希 |", "| 8 | half.txt | 读取中断，压缩包里的文件不完整 |"} {
		if !strings.Contains(zh, want) {
			t.Fatalf("中文说明缺少 %q:\n%s", want, zh)
		}
	}
	// 没有发起人语言（备份、归档或旧调用方）时用默认语言。
	if renderDataExportReadme(sampleDataExportSummary("")) != zh {
		t.Fatal("没有语言时说明文件应按默认语言生成")
	}
}

// 剔除清单里每一列的原因都是登记过的编码，说明文件里不会出现编码原文。
func TestDataExportStrippedReasonsAreRegistered(t *testing.T) {
	for table, columns := range tenantDataExportStrippedColumns {
		for column, reason := range columns {
			if !i18n.Has(reason) {
				t.Errorf("%s.%s 的原因 %q 没有登记", table, column, reason)
			}
		}
	}
}

// 备份记录的失败原因、删除前归档的备注存编码，列表按查看人的语言渲染；人工备份的备注是用户填写的，原样返回。
func TestTenantBackupItemsRenderSystemTextPerViewer(t *testing.T) {
	for _, kind := range []string{"manual", "archive", tenantDataExportType} {
		for attempt := 1; attempt <= tenantBackupMaxAttempts; attempt++ {
			if _, text := exportJobOutcome(tenantBackupExportJob{kind: kind, attempt: attempt}, context.Canceled); !i18n.Has(text) {
				t.Fatalf("%s 第 %d 次失败的说明 %q 没有登记", kind, attempt, text)
			}
		}
	}
	ctx := viewerContext(i18n.EnUS)
	archive := model.TenantBackupItem{Type: "archive", Error: "backup.record_failed", Remark: "backup.archive_remark_before_delete"}
	localizeTenantBackupItem(ctx, &archive)
	if archive.Error != "The backup failed. Check the server logs and create the backup again." || archive.Remark != "Archived automatically before deletion" {
		t.Fatalf("归档记录 = %q / %q", archive.Error, archive.Remark)
	}
	manual := model.TenantBackupItem{Type: "manual", Remark: "backup.archive_remark_before_delete"}
	localizeTenantBackupItem(ctx, &manual)
	if manual.Remark != "backup.archive_remark_before_delete" {
		t.Fatalf("人工备份的备注是用户填写的，不能翻译: %q", manual.Remark)
	}
}

// 恢复成新租户且没填新名称时，名称后缀按发起恢复的人的语言写入。
func TestRestoredTenantNameSuffixFollowsTheRequestLanguage(t *testing.T) {
	raw := json.RawMessage(`{"id":"t_old","name":"星河教育"}`)
	for lang, want := range map[i18n.Lang]string{i18n.ZhCN: "星河教育（恢复）", i18n.EnUS: "星河教育 (restored)"} {
		metadata, err := buildRestoredTenantMetadata(viewerContext(lang), "t_old", "t_new", "", raw)
		if err != nil {
			t.Fatal(err)
		}
		var row map[string]any
		if err := json.Unmarshal(metadata.Raw, &row); err != nil {
			t.Fatal(err)
		}
		if row["name"] != want {
			t.Fatalf("%s 恢复后的名称 = %v", lang, row["name"])
		}
	}
}

// 备份里人员与账号关联不完整时，恢复请求返回按编码创建的报错（不是服务器内部错误）。
func TestEmployeeRestoreErrorsAreCoded(t *testing.T) {
	tables := map[string]json.RawMessage{
		"admin_user":              json.RawMessage(`[{"id":1}]`),
		"admin_employee":          json.RawMessage(`[{"id":3,"primary_identity_id":null}]`),
		"admin_external_identity": json.RawMessage(`[]`),
	}
	message, ok := inputerror.Message(validateEmployeeRestoreLinks(tables))
	if !ok || message.Key != "backup.restore_employee_user_link_missing" {
		t.Fatalf("报错 = %v %v", message, ok)
	}
}

// 恢复时改写的系统文字都是登记过的 backup 编码，由各自的列表按查看人的语言渲染。
func TestRestoreRewritesStoreRegisteredKeys(t *testing.T) {
	for _, key := range []string{identityRestoreSyncRunMessage, "backup.restore_flow_cancelled", "backup.restore_notification_cancelled", tenantBackupPathUnavailableKey} {
		if !i18n.Has(key) {
			t.Fatalf("%s 没有登记", key)
		}
	}
	tables := map[string]json.RawMessage{"notification_delivery": json.RawMessage(`[{"id":2,"status":"failed","error":"smtp down"}]`)}
	if err := prepareNotificationRestore(tables); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tables["notification_delivery"]), `"error":"backup.restore_notification_cancelled"`) {
		t.Fatalf("取消的投递要存编码: %s", tables["notification_delivery"])
	}
}
