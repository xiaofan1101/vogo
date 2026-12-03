package system

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"vogo/internal/relations"
	"vogo/internal/testutil/sourcecheck"
)

func TestTenantRetentionDeleteSQLIsBoundedAndTenantScoped(t *testing.T) {
	for _, target := range []struct {
		table      string
		timeColumn string
	}{
		{"sys_log", "created_at"},
		{"sys_login_log", "login_time"},
		{"sys_cron_log", "created_at"},
		{"monitor_request_bucket", "bucket_at"},
		{"tenant_member_login_log", "created_at"},
		{"sms_send_log", "created_at"},
		{"sys_attachment_delete_queue", "processed_at"},
		{"monitor_alert_delivery", "updated_at"},
		{"config_instance", "last_seen_at"},
		{"config_release_message", "created_at"},
	} {
		sql, err := buildTenantRetentionDeleteSQL(target.table, target.timeColumn)
		if err != nil {
			t.Fatalf("build %s retention SQL: %v", target.table, err)
		}
		lower := strings.ToLower(sql)
		for _, expected := range []string{"tenant_id=$1", "limit $3", "for update skip locked", "delete from"} {
			if !strings.Contains(lower, expected) {
				t.Fatalf("%s retention SQL is not bounded and tenant scoped; missing %q", target.table, expected)
			}
		}
	}
	if _, err := buildTenantRetentionDeleteSQL("sys_config; DROP TABLE shared.admin_user", "created_at"); err == nil {
		t.Fatal("retention SQL builder must reject non-whitelisted identifiers")
	}
}

func TestTenantRetentionDeleteSQLKeepsActionableQueueRows(t *testing.T) {
	tests := []struct {
		table      string
		timeColumn string
		predicate  string
		forbidden  []string
	}{
		{
			table:      "sys_attachment_delete_queue",
			timeColumn: "processed_at",
			predicate:  "status in ('done','cancelled')",
			forbidden:  []string{"'pending'", "'provisioning'", "'processing'", "'failed'"},
		},
		{
			table:      "monitor_alert_delivery",
			timeColumn: "updated_at",
			predicate:  "status in ('sent','cancelled') or (status='failed' and retry_count >= 5)",
			forbidden:  []string{"'queued'", "'sending'"},
		},
		{
			table:      "sms_send_log",
			timeColumn: "created_at",
			predicate:  "status in ('sent','failed','unknown')",
			forbidden:  []string{"'queued'", "'sending'"},
		},
	}
	for _, test := range tests {
		sql, err := buildTenantRetentionDeleteSQL(test.table, test.timeColumn)
		if err != nil {
			t.Fatalf("build %s retention SQL: %v", test.table, err)
		}
		lower := strings.ToLower(sql)
		if !strings.Contains(lower, test.predicate) {
			t.Fatalf("%s retention SQL missing terminal-state predicate %q", test.table, test.predicate)
		}
		for _, forbidden := range test.forbidden {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s retention SQL must not include actionable state %s", test.table, forbidden)
			}
		}
	}
}

// 长轮询按命名空间取最新通知 ID：超过保留期的通知只有在同一命名空间已有更新的通知时才删除，
// 否则长期没有发布的命名空间会丢掉当前通知 ID，首次订阅（-1）拿不到它。
func TestReleaseMessageRetentionKeepsNewestNotificationPerNamespace(t *testing.T) {
	sql, err := buildTenantRetentionDeleteSQL("config_release_message", "created_at")
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(sql)
	for _, expected := range []string{
		"newer.tenant_id=config_release_message.tenant_id",
		"newer.namespace_id=config_release_message.namespace_id",
		"newer.id>config_release_message.id",
	} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("release message retention must keep the newest notification per namespace; missing %q", expected)
		}
	}
}

func TestDeleteInBatchesWithinBudgetDrainsBacklog(t *testing.T) {
	ctx := context.Background()
	backlog := 250
	batches := 0
	deleted, drained, err := DeleteInBatchesWithinBudget(ctx, 100, time.Minute, func() (int64, error) {
		batches++
		removed := min(backlog, 100)
		backlog -= removed
		return int64(removed), nil
	})
	if err != nil || !drained || deleted != 250 || batches != 3 || backlog != 0 {
		t.Fatalf("drain = deleted %d drained %v batches %d backlog %d err %v", deleted, drained, batches, backlog, err)
	}

	batches = 0
	deleted, drained, err = DeleteInBatchesWithinBudget(ctx, 100, 0, func() (int64, error) {
		batches++
		return 100, nil
	})
	if err != nil || drained || batches != 1 || deleted != 100 {
		t.Fatalf("an exhausted budget must run exactly one batch and report the backlog, got batches %d deleted %d drained %v err %v", batches, deleted, drained, err)
	}

	failure := errors.New("boom")
	if _, _, err = DeleteInBatchesWithinBudget(ctx, 100, time.Minute, func() (int64, error) { return 0, failure }); !errors.Is(err, failure) {
		t.Fatalf("batch error must be returned, got %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	batches = 0
	if _, _, err = DeleteInBatchesWithinBudget(cancelled, 100, time.Minute, func() (int64, error) {
		batches++
		return 100, nil
	}); err == nil || batches != 0 {
		t.Fatalf("a cancelled context must stop before the next batch, got batches %d err %v", batches, err)
	}
}

func TestGlobalRetentionDeleteSQLIsBoundedWithoutTenantFanout(t *testing.T) {
	for _, target := range []struct {
		table      string
		timeColumn string
	}{
		{"monitor_host_sample", "sampled_at"},
		{"tenant_package_sync_record", "created_at"},
	} {
		sql, err := buildGlobalRetentionDeleteSQL(target.table, target.timeColumn)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(sql)
		for _, expected := range []string{"public." + target.table, "limit $2", "for update skip locked", "delete from"} {
			if !strings.Contains(lower, expected) {
				t.Fatalf("global %s retention SQL missing %q", target.table, expected)
			}
		}
		if strings.Contains(lower, "tenant_id") {
			t.Fatalf("global %s retention must not fan out by tenant", target.table)
		}
	}
}

func TestDatabaseMaintenanceLoopHasHardUpperBound(t *testing.T) {
	if DatabaseMaintenanceMaxBatches < 1 || DatabaseMaintenanceMaxBatches > 20 {
		t.Fatalf("maintenance batch loop must have a small hard upper bound, got %d", DatabaseMaintenanceMaxBatches)
	}
	if DatabaseMaintenanceBatchSize*DatabaseMaintenanceMaxBatches > 20000 {
		t.Fatal("a maintenance run may affect too many rows per table")
	}
}

func TestExpiredExportCleanupKeepsAttachmentReferenceUntilStorageDeleteIsQueued(t *testing.T) {
	lower := strings.ToLower(buildExpiredExportUpdateSQL())
	for _, expected := range []string{
		"status='expired' and attachment_id>0",
		"returning target.id,victims.attachment_id",
		"for update skip locked",
		"limit $2",
	} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("expired export claim SQL missing %q", expected)
		}
	}
	if strings.Contains(lower, "attachment_id=0") || strings.Contains(lower, "file_data") {
		t.Fatal("claiming expired exports must preserve the attachment reference until storage cleanup succeeds")
	}

	source, err := os.ReadFile("exporttask/export_task.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.FunctionBody(t, string(source), "clearExpiredExportArtifact")
	deleteIndex := strings.Index(body, "DeleteGeneratedForTenant")
	clearIndex := strings.Index(body, "ClearExpiredExportAttachmentTx")
	if deleteIndex < 0 || clearIndex < 0 || deleteIndex >= clearIndex {
		t.Fatal("expired export cleanup must queue attachment deletion before clearing attachment_id")
	}
}

func TestSmsRecoverySQLIsBoundedAndNeverResends(t *testing.T) {
	lower := strings.ToLower(buildSmsRecoverySQL())
	for _, expected := range []string{
		"status='sending'", "set status='unknown'", "limit $3", "for update skip locked", "tenant_id=$1",
	} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("SMS recovery SQL missing %q", expected)
		}
	}
	if strings.Contains(lower, "set status='queued'") {
		t.Fatal("ambiguous SMS sends must never be automatically requeued")
	}
}

func TestTenantPurgePublicTablesExistInInitSQL(t *testing.T) {
	publicSQL, err := os.ReadFile("../../../manifest/sql/public.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tenantPurgePublicTables {
		if !strings.Contains(string(publicSQL), "CREATE TABLE public."+table+" (") {
			t.Fatalf("tenant purge target public.%s is missing from public.sql", table)
		}
	}
}

func TestTenantPurgeDeleteSQLIsBoundedAndWhitelisted(t *testing.T) {
	sql, err := buildTenantPurgeDeleteSQL("tenant_member")
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(sql)
	for _, expected := range []string{
		"shared.tenant_member", "tenant_id=$1", "limit $2", "for update skip locked", "ctid",
		"archive_status='purging'", "purge_after<=now()",
	} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("tenant purge SQL missing %q", expected)
		}
	}
	if _, err = buildTenantPurgeDeleteSQL("unknown_table"); err == nil {
		t.Fatal("tenant purge must reject a non-tenant table")
	}
	publicSQL, err := buildPublicTenantPurgeDeleteSQL("tenant_order")
	if err != nil {
		t.Fatal(err)
	}
	if lower = strings.ToLower(publicSQL); !strings.Contains(lower, "public.tenant_order") || !strings.Contains(lower, "limit $2") {
		t.Fatal("public tenant purge SQL must stay bounded and schema-qualified")
	}
	if _, err = buildPublicTenantPurgeDeleteSQL("tenant_backup_record"); err == nil {
		t.Fatal("archive backup records must be retained after tenant data purge")
	}
}

func TestOrphanProbeSQLIsReadOnlyAndTenantScoped(t *testing.T) {
	sql, err := buildTenantOrphanProbeSQL(relations.TenantOrphanRelation{
		ChildTable: "cms_article", ChildColumn: "category_id", ParentTable: "cms_category",
		ChildSoftDelete: true, ParentMustBeActive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(sql)
	for _, expected := range []string{"select count(*)", "child.tenant_id=$1", "parent.id is null", "child.deleted_at is null", "parent.deleted_at is null", "limit $2"} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("orphan probe SQL missing %q", expected)
		}
	}
	for _, forbidden := range []string{"delete ", "update ", "insert "} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("orphan scan must be read-only; found %q", forbidden)
		}
	}
}

func TestCmsBlockNaturalPageReferenceIsIncludedInOrphanScan(t *testing.T) {
	var relation *relations.TenantOrphanRelation
	for _, candidate := range relations.TenantOrphanRelations() {
		if candidate.ChildTable == "cms_block" && candidate.ChildColumn == "page_slug" {
			copy := candidate
			relation = &copy
			break
		}
	}
	if relation == nil {
		t.Fatal("cms_block.page_slug relation is missing from orphan scan metadata")
	}
	query, err := buildTenantOrphanProbeSQL(*relation)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(query)
	for _, expected := range []string{"parent.slug=child.page_slug", "child.page_slug is not null", "parent.id is null"} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("CMS natural-key orphan probe missing %q", expected)
		}
	}
	if strings.Contains(lower, "child.page_slug<>0") {
		t.Fatal("text natural-key orphan probe must not compare the page slug to a numeric zero")
	}
}

func TestHistoricalReferencesAllowSoftDeletedParentsInOrphanScan(t *testing.T) {
	historical := map[string]bool{
		"admin_notice_recipient.user_id":                 true,
		"agent_diagnostic_sample.node_id":                true,
		"agent_diagnostic_sample.runtime_environment_id": true,
		"config_release.namespace_id":                    true,
		"job_alert_event.execution_id":                   true,
		"job_alert_event.job_id":                         true,
		"job_alert_event.rule_id":                        true,
		"job_execution_attempt.agent_id":                 true,
		"job_execution.job_id":                           true,
		"job_execution.runtime_environment_id":           true,
		"job_execution_shard.assigned_agent_id":          true,
		"job_execution_shard.preferred_agent_id":         true,
		"monitor_alert_delivery.incident_id":             true,
		"monitor_alert_incident.rule_id":                 true,
		"sms_send_log.template_id":                       true,
		"sys_attachment_delete_queue.attachment_id":      true,
		"tenant_member_balance_log.member_id":            true,
		"tenant_member_checkin.member_id":                true,
		"tenant_member_login_log.member_id":              true,
		"tenant_member_notice_recipient.member_id":       true,
		"tenant_member_points_log.member_id":             true,
	}
	found := make(map[string]bool, len(historical))
	for _, relation := range relations.TenantOrphanRelations() {
		key := relation.ChildTable + "." + relation.ChildColumn
		if !historical[key] {
			continue
		}
		found[key] = true
		query, err := buildTenantOrphanProbeSQL(relation)
		if err != nil {
			t.Fatalf("build orphan SQL for %s: %v", key, err)
		}
		if strings.Contains(strings.ToLower(query), "parent.deleted_at is null") {
			t.Fatalf("historical reference %s must allow a soft-deleted parent", key)
		}
	}
	for key := range historical {
		if !found[key] {
			t.Fatalf("historical reference %s is missing from orphan metadata", key)
		}
	}
}

func TestStrongReferencesStillRequireActiveParentsInOrphanScan(t *testing.T) {
	for _, relation := range relations.TenantOrphanRelations() {
		if relation.ChildTable != "cms_article" || relation.ChildColumn != "category_id" {
			continue
		}
		query, err := buildTenantOrphanProbeSQL(relation)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.ToLower(query), "parent.deleted_at is null") {
			t.Fatal("strong CMS article/category relation must require an active parent")
		}
		return
	}
	t.Fatal("strong CMS article/category relation is missing from orphan metadata")
}

func TestTenantDeleteCreatesCompletedArchiveBeforeSoftDelete(t *testing.T) {
	tenantSource, err := os.ReadFile("../tenant/tenant.go")
	if err != nil {
		t.Fatal(err)
	}
	deleteBody := sourcecheck.MethodBody(t, string(tenantSource), "Delete")
	archiveIndex := strings.Index(deleteBody, "ExportArchive")
	deleteIndex := strings.Index(deleteBody, "tenantModel.Delete")
	if archiveIndex < 0 || deleteIndex < 0 || archiveIndex > deleteIndex {
		t.Fatal("tenant deletion must complete the archive backup before soft deletion")
	}
	for _, expected := range []string{`ArchiveStatus: "archived"`, "ArchivedAt:", "PurgeAfter:"} {
		if !strings.Contains(deleteBody, expected) {
			t.Fatalf("tenant deletion lifecycle missing %q", expected)
		}
	}

	backupSource, err := os.ReadFile("../tenant/backup/tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	archiveBody := sourcecheck.MethodBody(t, string(backupSource), "ExportArchive")
	for _, expected := range []string{`backupType: "archive"`, "executeExportJob"} {
		if !strings.Contains(archiveBody, expected) {
			t.Fatalf("archive backup must be synchronous and typed; missing %q", expected)
		}
	}
}

func TestTenantRestoreRejectsPurgeInProgress(t *testing.T) {
	backupSource, err := os.ReadFile("../tenant/backup/tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.FunctionBody(t, string(backupSource), "restoreTenantMetadataTx")
	for _, expected := range []string{"FOR UPDATE", "archive_status", `"purging"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("tenant restore must reject a concurrent purge; missing %q", expected)
		}
	}
}

func TestDatabaseMaintenanceOrphanScanPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL integrity scan")
	}
	if err := ScanOrphanDataCron(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// 保留条件含 OR 时必须整体加括号，否则会越过租户和时间条件，删掉其他租户或未到期的记录。
func TestRetentionPredicateIsParenthesized(t *testing.T) {
	sql, err := buildTenantRetentionDeleteSQL("monitor_alert_delivery", "updated_at")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "updated_at<$2 AND (status IN ('sent','cancelled') OR (status='failed' AND retry_count >= 5))") {
		t.Fatalf("the retention predicate must be parenthesized: %s", sql)
	}
}
