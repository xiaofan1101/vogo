package service

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

const (
	databaseMaintenanceBatchSize  = 1000
	databaseMaintenanceMaxBatches = 10
	smsRecoveryBatchSize          = 500
	tenantPurgeBatchSize          = 1000
	tenantPurgeTenantLimit        = 5
	orphanScanRowLimit            = 1001
)

var maintenanceIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type tenantRetentionTarget struct {
	TimeColumn string
	Predicate  string
}

var tenantRetentionTargets = map[string]tenantRetentionTarget{
	"monitor_request_bucket":      {TimeColumn: "bucket_at"},
	"sys_cron_log":                {TimeColumn: "created_at", Predicate: "status IN (1,2,4,5)"},
	"sys_log":                     {TimeColumn: "created_at", Predicate: "status IN (1,2)"},
	"sys_login_log":               {TimeColumn: "login_time"},
	"tenant_member_login_log":     {TimeColumn: "created_at"},
	"sms_send_log":                {TimeColumn: "created_at", Predicate: "status IN ('sent','failed','unknown')"},
	"sys_attachment_delete_queue": {TimeColumn: "processed_at", Predicate: "status IN ('done','cancelled')"},
	"monitor_alert_delivery":      {TimeColumn: "updated_at", Predicate: "status IN ('sent','cancelled')"},
	"config_instance":             {TimeColumn: "last_seen_at"},
}

var globalRetentionTargets = map[string]string{
	"monitor_host_sample":        "sampled_at",
	"tenant_package_sync_record": "created_at",
}

func buildTenantRetentionDeleteSQL(table, timeColumn string) (string, error) {
	target, ok := tenantRetentionTargets[table]
	if !ok || target.TimeColumn != timeColumn || !maintenanceIdentifierPattern.MatchString(table) ||
		!maintenanceIdentifierPattern.MatchString(timeColumn) {
		return "", fmt.Errorf("不允许的保留策略清理目标")
	}
	predicate := ""
	if target.Predicate != "" {
		predicate = " AND " + target.Predicate
	}
	return fmt.Sprintf(`
		WITH victims AS (
			SELECT ctid FROM %s
			 WHERE tenant_id=$1 AND %s<$2%s
			 ORDER BY %s,ctid
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		DELETE FROM %s target USING victims
		 WHERE target.ctid=victims.ctid
	`, table, timeColumn, predicate, timeColumn, table), nil
}

func buildGlobalRetentionDeleteSQL(table, timeColumn string) (string, error) {
	allowedColumn, ok := globalRetentionTargets[table]
	if !ok || allowedColumn != timeColumn || !maintenanceIdentifierPattern.MatchString(table) ||
		!maintenanceIdentifierPattern.MatchString(timeColumn) {
		return "", fmt.Errorf("不允许的全局保留策略清理目标")
	}
	return fmt.Sprintf(`
		WITH victims AS (
			SELECT ctid FROM public.%s
			 WHERE %s<$1
			 ORDER BY %s,ctid
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		DELETE FROM public.%s target USING victims
		 WHERE target.ctid=victims.ctid
	`, table, timeColumn, timeColumn, table), nil
}

func deleteTenantRetentionBatchTx(
	ctx context.Context,
	tx gdb.TX,
	table string,
	timeColumn string,
	tenantID string,
	cutoff time.Time,
	limit int,
) (int64, error) {
	query, err := buildTenantRetentionDeleteSQL(table, timeColumn)
	if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, query, tenantID, cutoff, normalizeMaintenanceBatchSize(limit))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func deleteTenantRetentionBatchesTx(
	ctx context.Context,
	tx gdb.TX,
	table string,
	timeColumn string,
	tenantID string,
	cutoff time.Time,
) error {
	for range databaseMaintenanceMaxBatches {
		rowsAffected, err := deleteTenantRetentionBatchTx(
			ctx, tx, table, timeColumn, tenantID, cutoff, databaseMaintenanceBatchSize,
		)
		if err != nil {
			return err
		}
		if rowsAffected < databaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}

func deleteGlobalRetentionBatchesTx(
	ctx context.Context,
	tx gdb.TX,
	table string,
	timeColumn string,
	cutoff time.Time,
) error {
	query, err := buildGlobalRetentionDeleteSQL(table, timeColumn)
	if err != nil {
		return err
	}
	for range databaseMaintenanceMaxBatches {
		result, err := tx.ExecContext(ctx, query, cutoff, databaseMaintenanceBatchSize)
		if err != nil {
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected < databaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}

func normalizeMaintenanceBatchSize(limit int) int {
	if limit < 1 {
		return 1
	}
	if limit > 5000 {
		return 5000
	}
	return limit
}

func buildExpiredExportUpdateSQL() string {
	return `
		WITH victims AS (
			SELECT id,attachment_id FROM sys_export_task
			 WHERE tenant_id=$1 AND deleted_at IS NULL
			   AND ((status='succeeded' AND expires_at IS NOT NULL AND expires_at<=NOW())
			        OR (status='expired' AND attachment_id>0))
			 ORDER BY expires_at NULLS FIRST,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		UPDATE sys_export_task target
		   SET status='expired',progress=100,
		       error='导出文件已按保留策略清理',updated_at=NOW()
		  FROM victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
		 RETURNING target.id,victims.attachment_id
	`
}

type expiredExportTaskArtifact struct {
	Id           int64 `json:"id"`
	AttachmentId int64 `json:"attachment_id"`
}

func claimExpiredExportArtifactsTx(ctx context.Context, tx gdb.TX, tenantId string, limit int) ([]expiredExportTaskArtifact, error) {
	artifacts := []expiredExportTaskArtifact{}
	err := tx.Ctx(ctx).Raw(buildExpiredExportUpdateSQL(), tenantId, normalizeMaintenanceBatchSize(limit)).Scan(&artifacts)
	return artifacts, err
}

func clearExpiredExportAttachmentTx(ctx context.Context, tx gdb.TX, tenantID string, artifact expiredExportTaskArtifact) error {
	if artifact.Id <= 0 {
		return fmt.Errorf("导出任务标识无效")
	}
	result, err := dao.SysExportTask.Ctx(ctx).TX(tx).
		Where(do.SysExportTask{TenantId: tenantID, Id: artifact.Id, Status: "expired", AttachmentId: artifact.AttachmentId}).
		Data(do.SysExportTask{AttachmentId: 0}).
		Update()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("导出任务附件引用已变化")
	}
	return nil
}

func buildSmsRecoverySQL() string {
	return `
		WITH victims AS (
			SELECT id FROM sms_send_log
			 WHERE tenant_id=$1 AND status='sending' AND created_at<$2
			 ORDER BY created_at,id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $3
		)
		UPDATE sms_send_log target
		   SET status='unknown',error='短信发送结果超时未确认，需要与供应商对账'
		  FROM victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id AND target.status='sending'
	`
}

func recoverStaleSmsSendsCron(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-smsSendingRecoveryAge)
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.ExecContext(ctx, buildSmsRecoverySQL(), scope.Id, cutoff, smsRecoveryBatchSize)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

var tenantPurgePublicTables = []string{
	"open_api_access_locator",
	"agent_identity_locator",
	"tenant_quota",
	"tenant_renewal_record",
	"tenant_subscription",
	"tenant_payment_reconcile",
	"tenant_refund",
	"tenant_invoice",
	"tenant_contract",
	"tenant_payment",
	"tenant_order",
	"tenant_schema_version",
}

var tenantPurgePublicTableSet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(tenantPurgePublicTables))
	for _, table := range tenantPurgePublicTables {
		result[table] = struct{}{}
	}
	return result
}()

func buildTenantPurgeDeleteSQL(schemaName, table string) (string, error) {
	qualified, err := tenantQualifiedTable(schemaName, table)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`
		WITH victims AS (
			SELECT ctid FROM %s
			 WHERE tenant_id=$1
			   AND EXISTS (
			       SELECT 1 FROM public.tenant lifecycle
			        WHERE lifecycle.id=$1
			          AND lifecycle.deleted_at IS NOT NULL
			          AND lifecycle.archive_status='purging'
			          AND lifecycle.purge_after<=NOW()
			   )
			 ORDER BY ctid
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		DELETE FROM %s target USING victims
		 WHERE target.ctid=victims.ctid
	`, qualified, qualified), nil
}

func buildPublicTenantPurgeDeleteSQL(table string) (string, error) {
	if _, ok := tenantPurgePublicTableSet[table]; !ok || !maintenanceIdentifierPattern.MatchString(table) {
		return "", fmt.Errorf("不允许的 public 租户清理目标")
	}
	qualified := "public." + table
	return fmt.Sprintf(`
		WITH victims AS (
			SELECT ctid FROM %s
			 WHERE tenant_id=$1
			   AND EXISTS (
			       SELECT 1 FROM public.tenant lifecycle
			        WHERE lifecycle.id=$1
			          AND lifecycle.deleted_at IS NOT NULL
			          AND lifecycle.archive_status='purging'
			          AND lifecycle.purge_after<=NOW()
			   )
			 ORDER BY ctid
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		DELETE FROM %s target USING victims
		 WHERE target.ctid=victims.ctid
	`, qualified, qualified), nil
}

func buildTenantPurgeExistsSQL(schemaName, table string) (string, error) {
	qualified, err := tenantQualifiedTable(schemaName, table)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE tenant_id=$1 LIMIT 1)", qualified), nil
}

func buildPublicTenantPurgeExistsSQL(table string) (string, error) {
	if _, ok := tenantPurgePublicTableSet[table]; !ok || !maintenanceIdentifierPattern.MatchString(table) {
		return "", fmt.Errorf("不允许的 public 租户清理目标")
	}
	return fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM public.%s WHERE tenant_id=$1 LIMIT 1)", table), nil
}

func purgeArchivedTenantsCron(ctx context.Context) error {
	scopes, err := listTenantPurgeScopes(ctx)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		claimed, err := claimTenantPurge(ctx, scope.Id)
		if err != nil {
			return fmt.Errorf("租户 %s 进入清理状态失败: %w", scope.Id, err)
		}
		if !claimed {
			continue
		}
		if _, err := purgeTenantDataBatch(ctx, scope); err != nil {
			return fmt.Errorf("租户 %s 数据清理失败: %w", scope.Id, err)
		}
	}
	return nil
}

func listTenantPurgeScopes(ctx context.Context) ([]tenantScope, error) {
	var scopes []tenantScope
	err := g.DB().Ctx(ctx).Raw(`
		SELECT tenant.id,tenant.schema_mode,tenant.schema_name
		  FROM public.tenant tenant
		 WHERE tenant.id<>'default'
		   AND tenant.deleted_at IS NOT NULL
		   AND tenant.archive_status IN ('archived','purging')
		   AND tenant.purge_after IS NOT NULL
		   AND tenant.purge_after<=NOW()
		   AND EXISTS (
		       SELECT 1 FROM public.tenant_backup_record backup
		        WHERE backup.tenant_id=tenant.id
		          AND backup.type='archive'
		          AND backup.status='success'
		   )
		 ORDER BY tenant.purge_after,tenant.id
		 LIMIT $1
	`, tenantPurgeTenantLimit).Scan(&scopes)
	if err != nil {
		return nil, err
	}
	if scopes == nil {
		scopes = []tenantScope{}
	}
	return scopes, nil
}

func claimTenantPurge(ctx context.Context, tenantId string) (bool, error) {
	claimed := false
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		var state struct {
			ArchiveStatus string `json:"archive_status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT archive_status
			  FROM public.tenant
			 WHERE id=$1 AND id<>'default' AND deleted_at IS NOT NULL
			   AND purge_after IS NOT NULL AND purge_after<=NOW()
			 FOR UPDATE
		`, tenantId).Scan(&state); err != nil && !isNoRowsError(err) {
			return err
		}
		if state.ArchiveStatus != "archived" && state.ArchiveStatus != "purging" {
			return nil
		}
		value, err := tx.Ctx(ctx).Raw(`
			SELECT EXISTS(
				SELECT 1 FROM public.tenant_backup_record
				 WHERE tenant_id=$1 AND type='archive' AND status='success'
			)
		`, tenantId).Value()
		if err != nil {
			return err
		}
		if !value.Bool() {
			return nil
		}
		if state.ArchiveStatus == "archived" {
			result, err := tx.ExecContext(ctx, `
				UPDATE public.tenant SET archive_status='purging',updated_at=NOW()
				 WHERE id=$1 AND archive_status='archived' AND deleted_at IS NOT NULL
			`, tenantId)
			if err != nil {
				return err
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rowsAffected != 1 {
				return nil
			}
		}
		claimed = true
		return nil
	})
	return claimed, err
}

func purgeTenantDataBatch(ctx context.Context, scope tenantScope) (bool, error) {
	// 租户归档当前是 JSON 数据快照，附件只保存对象定位元数据；这里仅清理数据库记录，
	// 不删除归档恢复仍依赖的 local/S3/MinIO/OSS 对象。
	completed := false
	err := Tenant().withResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var state struct {
			ArchiveStatus string `json:"archive_status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT archive_status FROM public.tenant
			 WHERE id=$1 AND deleted_at IS NOT NULL FOR UPDATE
		`, scope.Id).Scan(&state); err != nil && !isNoRowsError(err) {
			return err
		}
		if state.ArchiveStatus != "purging" {
			return nil
		}
		schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
		if err != nil {
			return err
		}
		for _, table := range tenantScopedTableNames() {
			query, err := buildTenantPurgeDeleteSQL(schemaName, table)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, query, scope.Id, tenantPurgeBatchSize); err != nil {
				return err
			}
		}
		for _, table := range tenantPurgePublicTables {
			query, err := buildPublicTenantPurgeDeleteSQL(table)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, query, scope.Id, tenantPurgeBatchSize); err != nil {
				return err
			}
		}
		remaining, err := tenantPurgeHasRemainingRowsTx(ctx, tx, scope.Id, schemaName)
		if err != nil || remaining {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE public.tenant SET archive_status='purged',updated_at=NOW()
			 WHERE id=$1 AND archive_status='purging' AND deleted_at IS NOT NULL
		`, scope.Id)
		if err != nil {
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		completed = rowsAffected == 1
		return nil
	})
	return completed, err
}

func tenantPurgeHasRemainingRowsTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) (bool, error) {
	for _, table := range tenantScopedTableNames() {
		query, err := buildTenantPurgeExistsSQL(schemaName, table)
		if err != nil {
			return false, err
		}
		value, err := tx.Ctx(ctx).Raw(query, tenantId).Value()
		if err != nil {
			return false, err
		}
		if value.Bool() {
			return true, nil
		}
	}
	for _, table := range tenantPurgePublicTables {
		query, err := buildPublicTenantPurgeExistsSQL(table)
		if err != nil {
			return false, err
		}
		value, err := tx.Ctx(ctx).Raw(query, tenantId).Value()
		if err != nil {
			return false, err
		}
		if value.Bool() {
			return true, nil
		}
	}
	return false, nil
}

type tenantOrphanRelation struct {
	ChildTable         string
	ChildColumn        string
	ParentTable        string
	ParentColumn       string
	TextReference      bool
	ChildSoftDelete    bool
	ParentMustBeActive bool
}

var tenantSoftDeleteTables = map[string]bool{
	"admin_user_role": true, "admin_user_data_scope": true, "admin_role_menu": true, "admin_role_dept": true,
	"admin_dept": true, "admin_menu": true, "admin_notice": true, "admin_notice_recipient": true,
	"admin_post": true, "admin_role": true, "admin_user": true,
	"agent_certificate_authority": true, "agent_configuration": true,
	"agent_enrollment_ticket": true, "agent_node": true, "agent_node_certificate": true,
	"agent_runtime_environment": true, "cms_article": true, "cms_block": true,
	"cms_category": true, "cms_page": true,
	"config_app": true, "config_cluster": true, "config_environment": true,
	"config_item": true, "config_namespace": true, "config_namespace_link": true,
	"gen_codes": true, "job_alert_event": true, "job_alert_rule": true,
	"job_definition": true, "job_dependency": true, "job_execution": true,
	"job_execution_attempt": true, "job_execution_shard": true, "job_log_chunk": true,
	"monitor_alert_incident": true, "monitor_alert_rule": true, "sms_template": true,
	"sms_variable": true, "sys_attachment": true, "sys_config": true, "sys_cron": true,
	"sys_dict_data": true, "sys_dict_type": true, "sys_export_task": true,
	"tenant_member": true, "tenant_member_group": true, "tenant_member_group_menu": true,
	"tenant_member_level": true, "tenant_member_menu": true, "tenant_member_notice": true,
	"tenant_member_notice_recipient": true,
}

// tenantHistoricalReferences lists snapshot/history relations whose parent may be soft-deleted.
// Every relation not listed here is a strong relation and requires an active parent when that
// parent supports soft deletion. Physical parent loss is still reported for both relation kinds.
var tenantHistoricalReferences = map[string]bool{
	"admin_external_identity.user_id":                true,
	"admin_employee.primary_dept_id":                 true,
	"admin_employee.user_id":                         true,
	"admin_employee_department.dept_id":              true,
	"admin_identity_org_unit.dept_id":                true,
	"admin_identity_mapping.role_id":                 true,
	"admin_identity_role_grant.role_id":              true,
	"admin_identity_role_grant.user_id":              true,
	"admin_notice_recipient.user_id":                 true,
	"agent_diagnostic_sample.node_id":                true,
	"agent_diagnostic_sample.runtime_environment_id": true,
	"config_release.namespace_id":                    true,
	"job_alert_event.execution_id":                   true,
	"job_alert_event.job_id":                         true,
	"job_alert_event.rule_id":                        true,
	"job_execution.job_id":                           true,
	"job_execution.runtime_environment_id":           true,
	"job_execution_attempt.agent_id":                 true,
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

func tenantOrphanParentMustBeActive(childTable, childColumn, parentTable string) bool {
	if !tenantSoftDeleteTables[parentTable] {
		return false
	}
	return !tenantHistoricalReferences[childTable+"."+childColumn]
}

func buildTenantOrphanProbeSQL(relation tenantOrphanRelation) (string, error) {
	parentColumn := relation.ParentColumn
	if parentColumn == "" {
		parentColumn = "id"
	}
	for _, identifier := range []string{relation.ChildTable, relation.ChildColumn, relation.ParentTable, parentColumn} {
		if !maintenanceIdentifierPattern.MatchString(identifier) {
			return "", fmt.Errorf("无效的孤儿巡检标识符")
		}
	}
	if _, ok := tenantScopedTableSet[relation.ChildTable]; !ok {
		return "", fmt.Errorf("无效的孤儿巡检子表")
	}
	if _, ok := tenantScopedTableSet[relation.ParentTable]; !ok {
		return "", fmt.Errorf("无效的孤儿巡检父表")
	}
	parentJoin := ""
	if relation.ParentMustBeActive {
		parentJoin = " AND parent.deleted_at IS NULL"
	}
	childFilter := ""
	if relation.ChildSoftDelete {
		childFilter = " AND child.deleted_at IS NULL"
	}
	zeroFilter := fmt.Sprintf(" AND child.%s<>0", relation.ChildColumn)
	if relation.TextReference {
		zeroFilter = ""
	}
	return fmt.Sprintf(`
		SELECT COUNT(*) FROM (
			SELECT 1
			  FROM %s child
			  LEFT JOIN %s parent
			    ON parent.tenant_id=child.tenant_id
			   AND parent.%s=child.%s%s
			 WHERE child.tenant_id=$1%s
			   AND child.%s IS NOT NULL
			   %s
			   AND parent.id IS NULL
			 LIMIT $2
		) orphan_rows
	`, relation.ChildTable, relation.ParentTable, parentColumn, relation.ChildColumn, parentJoin, childFilter,
		relation.ChildColumn, zeroFilter), nil
}

func tenantOrphanRelations() []tenantOrphanRelation {
	relations := make([]tenantOrphanRelation, 0)
	for childTable, columns := range tenantRestoreReferenceColumns {
		if _, ok := tenantScopedTableSet[childTable]; !ok {
			continue
		}
		for childColumn, parentTable := range columns {
			if childTable == "notification_delivery" || flowSnapshotReferences[childTable+"."+childColumn] || managedAPIRevocableReferences[childTable+"."+childColumn] {
				continue
			}
			if _, ok := tenantScopedTableSet[parentTable]; !ok {
				continue
			}
			relations = append(relations, tenantOrphanRelation{
				ChildTable: childTable, ChildColumn: childColumn, ParentTable: parentTable,
				ChildSoftDelete:    tenantSoftDeleteTables[childTable],
				ParentMustBeActive: tenantOrphanParentMustBeActive(childTable, childColumn, parentTable),
			})
		}
	}
	relations = append(relations, tenantOrphanRelation{
		ChildTable: "sys_dict_data", ChildColumn: "dict_type", ParentTable: "sys_dict_type", ParentColumn: "type", TextReference: true,
		ChildSoftDelete: true, ParentMustBeActive: true,
	})
	relations = append(relations, tenantOrphanRelation{
		ChildTable: "cms_block", ChildColumn: "page_slug", ParentTable: "cms_page", ParentColumn: "slug", TextReference: true,
		ChildSoftDelete:    tenantSoftDeleteTables["cms_block"],
		ParentMustBeActive: tenantOrphanParentMustBeActive("cms_block", "page_slug", "cms_page"),
	})
	sort.Slice(relations, func(i, j int) bool {
		left := relations[i].ChildTable + "." + relations[i].ChildColumn
		right := relations[j].ChildTable + "." + relations[j].ChildColumn
		return left < right
	})
	return relations
}

func scanOrphanDataCron(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	found := make([]string, 0)
	relations := tenantOrphanRelations()
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			for _, relation := range relations {
				query, err := buildTenantOrphanProbeSQL(relation)
				if err != nil {
					return err
				}
				value, err := tx.Ctx(ctx).Raw(query, scope.Id, orphanScanRowLimit).Value()
				if err != nil {
					return err
				}
				if count := value.Int64(); count > 0 {
					found = append(found, scope.Id+":"+relation.ChildTable+"."+relation.ChildColumn+"->"+relation.ParentTable+"="+formatOrphanCount(count))
				}
			}
			locators, err := scanManagedAPILocatorsTx(ctx, tx, scope.Id)
			if err != nil {
				return err
			}
			found = append(found, locators...)
			return nil
		}); err != nil {
			return err
		}
	}
	publicFound, err := scanPublicOrphanRelations(ctx)
	if err != nil {
		return err
	}
	found = append(found, publicFound...)
	if len(found) == 0 {
		return nil
	}
	const maxReported = 20
	reported := found
	if len(reported) > maxReported {
		reported = reported[:maxReported]
	}
	return gerror.Newf("发现 %d 类孤儿关系，请人工修复：%s", len(found), strings.Join(reported, ", "))
}

func formatOrphanCount(count int64) string {
	if count >= orphanScanRowLimit {
		return strconv.Itoa(orphanScanRowLimit-1) + "+"
	}
	return strconv.FormatInt(count, 10)
}

func scanPublicOrphanRelations(ctx context.Context) ([]string, error) {
	queries := map[string]string{
		"tenant.package_id->tenant_package":                   `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant child LEFT JOIN public.tenant_package parent ON parent.id=child.package_id AND parent.deleted_at IS NULL WHERE child.deleted_at IS NULL AND child.package_id IS NOT NULL AND parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_order.tenant_id->tenant":                      `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_order child LEFT JOIN public.tenant parent ON parent.id=child.tenant_id WHERE child.deleted_at IS NULL AND parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_order.package_id->tenant_package":             `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_order child LEFT JOIN public.tenant_package parent ON parent.id=child.package_id AND parent.deleted_at IS NULL WHERE child.deleted_at IS NULL AND parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_payment.order_id->tenant_order":               `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_payment child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_refund.order_id->tenant_order":                `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_refund child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_invoice.order_id->tenant_order":               `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_invoice child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE child.deleted_at IS NULL AND parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_contract.order_id->tenant_order":              `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_contract child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE child.deleted_at IS NULL AND parent.id IS NULL LIMIT $1) orphan_rows`,
		"tenant_payment_reconcile.payment_id->tenant_payment": `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_payment_reconcile child LEFT JOIN public.tenant_payment parent ON parent.id=child.payment_id AND parent.tenant_id=child.tenant_id WHERE parent.id IS NULL LIMIT $1) orphan_rows`,
	}
	names := make([]string, 0, len(queries))
	for name := range queries {
		names = append(names, name)
	}
	sort.Strings(names)
	found := make([]string, 0)
	for _, name := range names {
		value, err := g.DB().Ctx(ctx).Raw(queries[name], orphanScanRowLimit).Value()
		if err != nil {
			return nil, err
		}
		if count := value.Int64(); count > 0 {
			found = append(found, "public:"+name+"="+formatOrphanCount(count))
		}
	}
	return found, nil
}
