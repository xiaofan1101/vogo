package exporttask

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestNormalizeExportTaskQueryUsesPerTypeWhitelist(t *testing.T) {
	query, err := normalizeExportTaskQuery("member", map[string]any{"keyword": " alice ", "groupId": "12", "status": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if query["keyword"] != "alice" || query["groupId"] != int64(12) || query["status"] != 1 {
		t.Fatalf("normalized query=%#v", query)
	}
	if _, err = normalizeExportTaskQuery("member", map[string]any{"tenantId": "other"}); err == nil {
		t.Fatal("tenant selector must never be accepted from an export query")
	}
	if _, err = normalizeExportTaskQuery("unknown", map[string]any{}); err == nil {
		t.Fatal("unknown export type must be rejected")
	}
}

func TestAsyncExportLimitsRemainBounded(t *testing.T) {
	if maxExportTaskRows != 50_000 {
		t.Fatalf("max rows=%d", maxExportTaskRows)
	}
	if exportTaskPageSize < 1 || exportTaskPageSize > 1000 {
		t.Fatalf("page size=%d is not bounded", exportTaskPageSize)
	}
}

func TestExportTaskReadPathsAreOwnerScopedAndRecheckSourcePermission(t *testing.T) {
	content, err := os.ReadFile("export_task.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	ownerGuards := strings.Count(source, "Where(\"t.created_by\", bizctx.UserID(ctx))") +
		strings.Count(source, "CreatedBy: bizctx.UserID(ctx)")
	if ownerGuards < 3 {
		t.Fatalf("export task list, detail and download must be owner-scoped, found %d guards", ownerGuards)
	}
	if !strings.Contains(source, "exportTypePermission[exportType]") || !strings.Contains(source, "导出数据权限已失效") {
		t.Fatal("export download must recheck the source data permission")
	}
}

func TestAsyncExportArtifactsUseAttachmentStorageInsteadOfDatabaseBlobs(t *testing.T) {
	sql, err := os.ReadFile("../../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?s)CREATE TABLE shared\.sys_export_task\s*\((.*?)\n\);`).FindSubmatch(sql)
	if len(match) != 2 {
		t.Fatal("shared.sys_export_task definition not found")
	}
	exportTable := string(match[1])
	if strings.Contains(exportTable, "file_data bytea") {
		t.Fatal("async export artifacts must not be stored as PostgreSQL bytea")
	}
	if !strings.Contains(exportTable, "attachment_id bigint") {
		t.Fatal("async export tasks must reference the shared attachment storage metadata")
	}

	content, err := os.ReadFile("export_task.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	for _, forbidden := range []string{"FileData:", "octet_length(file_data)", "file_data,expires_at"} {
		if strings.Contains(source, forbidden) {
			t.Fatalf("export task service still uses database blob storage: %s", forbidden)
		}
	}
	for _, expected := range []string{"StoreGeneratedCSV", "OpenForTenant", "DeleteGeneratedForTenant"} {
		if !strings.Contains(source, expected) {
			t.Fatalf("export task attachment lifecycle is incomplete; missing %s", expected)
		}
	}
}

func TestExportStatusFilterFollowsEachListPage(t *testing.T) {
	if _, err := normalizeExportTaskQuery("oper_log", map[string]any{"status": 3}); err != nil {
		t.Fatalf("operation logs can be filtered by the pending-confirmation status: %v", err)
	}
	for _, exportType := range []string{"login_log", "user", "member"} {
		if _, err := normalizeExportTaskQuery(exportType, map[string]any{"status": 3}); err == nil {
			t.Fatalf("%s has no status 3", exportType)
		}
	}
}
