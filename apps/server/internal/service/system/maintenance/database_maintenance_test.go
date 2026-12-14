package maintenance

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/relations"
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

func TestGlobalRetentionDeleteSQLIsBoundedWithoutTenantFanout(t *testing.T) {
	for _, target := range []struct {
		table      string
		timeColumn string
	}{
		{"monitor_host_sample", "sampled_at"},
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

func TestTenantPurgeDeleteSQLIsBoundedAndWhitelisted(t *testing.T) {
	sql, err := buildTenantPurgeDeleteSQL("tenant_member")
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(sql)
	for _, expected := range []string{
		"shared.tenant_member", "tenant_id=$1", "limit $2", "for update skip locked", "order by id",
		"archive_status='purging'", "purge_after<=now()",
	} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("tenant purge SQL missing %q", expected)
		}
	}
	// 按 ctid 排序要把这个租户剩下的行全部读出来排序，租户占比大时整表扫描、读到别的租户的数据页；按主键顺序走主键索引。
	if strings.Contains(lower, "order by ctid") {
		t.Fatal("tenant purge must take a batch in primary-key order, not ctid order")
	}
	sessionSQL, err := buildTenantPurgeDeleteSQL("auth_session_version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(sessionSQL), "order by principal_type,principal_id") {
		t.Fatalf("a table keyed by (tenant_id, ...) without id must follow its own primary key:\n%s", sessionSQL)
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
	if strings.Contains(lower, "order by") {
		t.Fatal("public tenant purge must stop at the batch size through the tenant index instead of sorting every remaining row")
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

func TestDictDataNaturalTypeReferenceIsIncludedInOrphanScan(t *testing.T) {
	var relation *relations.TenantOrphanRelation
	for _, candidate := range relations.TenantOrphanRelations() {
		if candidate.ChildTable == "sys_dict_data" && candidate.ChildColumn == "dict_type" {
			copy := candidate
			relation = &copy
			break
		}
	}
	if relation == nil {
		t.Fatal("sys_dict_data.dict_type relation is missing from orphan scan metadata")
	}
	query, err := buildTenantOrphanProbeSQL(*relation)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(query)
	for _, expected := range []string{"parent.type=child.dict_type", "child.dict_type is not null", "parent.id is null"} {
		if !strings.Contains(lower, expected) {
			t.Fatalf("dictionary natural-key orphan probe missing %q", expected)
		}
	}
	if strings.Contains(lower, "child.dict_type<>0") {
		t.Fatal("text natural-key orphan probe must not compare the dictionary type to a numeric zero")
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

// 平台表巡检里两端都随租户清理删除的关系（如付款记录指向订单），父表都要在 tenantPurgePublicChildReferences 里等子记录先删完，
// 否则分批清理的中途父记录先删光，剩下的子记录在巡检里报成孤儿。
func TestTenantPurgeWaitsForEveryPublicChildBeforeItsParent(t *testing.T) {
	for name := range publicOrphanRelationQueries {
		reference, parent, found := strings.Cut(name, "->")
		child, _, _ := strings.Cut(reference, ".")
		if !found {
			t.Fatalf("public orphan relation %q must be named child.column->parent", name)
		}
		_, childPurged := tenantPurgePublicTableSet[child]
		_, parentPurged := tenantPurgePublicTableSet[parent]
		if !childPurged || !parentPurged {
			continue
		}
		if !slices.Contains(tenantPurgePublicChildReferences[parent], reference) {
			t.Errorf("tenant purge deletes %s before %s is gone: add %q to tenantPurgePublicChildReferences[%q]", parent, reference, reference, parent)
		}
		sql, err := buildPublicTenantPurgeDeleteSQL(parent)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sql, "public."+child+" child") {
			t.Errorf("purge SQL of %s does not wait for %s", parent, child)
		}
	}
}
