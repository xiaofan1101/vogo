package system

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/relations"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/tenancy"
)

const (
	DatabaseMaintenanceBatchSize  = 1000
	DatabaseMaintenanceMaxBatches = 10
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
	"monitor_request_bucket":  {TimeColumn: "bucket_at"},
	"sys_cron_log":            {TimeColumn: "created_at", Predicate: "status IN (1,2,4,5)"},
	"sys_log":                 {TimeColumn: "created_at", Predicate: "status IN (1,2)"},
	"sys_login_log":           {TimeColumn: "login_time"},
	"tenant_member_login_log": {TimeColumn: "created_at"},
	"sms_send_log":            {TimeColumn: "created_at", Predicate: "status IN ('sent','failed','unknown')"},
	// 附件还在（含回收站）时，已完成的记录就是文件的存储定位快照，必须保留。
	"sys_attachment_delete_queue": {TimeColumn: "processed_at", Predicate: "status IN ('done','cancelled') AND NOT EXISTS (SELECT 1 FROM sys_attachment a WHERE a.tenant_id=sys_attachment_delete_queue.tenant_id AND a.id=sys_attachment_delete_queue.attachment_id)"},
	// 用尽重试次数（5 次）的失败投递不会再发送，和已发送、已取消的一样按保留期清理；排队中和发送中的保留。
	"monitor_alert_delivery": {TimeColumn: "updated_at", Predicate: "status IN ('sent','cancelled') OR (status='failed' AND retry_count >= 5)"},
	"sys_export_task":        {TimeColumn: "updated_at", Predicate: "status IN ('failed','cancelled','expired') AND attachment_id=0"},
	"config_instance":        {TimeColumn: "last_seen_at"},
	// 长轮询只取每个命名空间最新的通知 ID（MAX(id)），已被同一命名空间更新通知取代的旧消息不再被读取；
	// 每个命名空间最新的一条无论多旧都保留，长期没有发布的命名空间在首次订阅（-1）时仍能拿到当前通知 ID。
	"config_release_message": {TimeColumn: "created_at", Predicate: "EXISTS (SELECT 1 FROM config_release_message newer WHERE newer.tenant_id=config_release_message.tenant_id AND newer.namespace_id=config_release_message.namespace_id AND newer.id>config_release_message.id)"},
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
		// 加括号：条件里有 OR 时不能和前面的租户、时间条件串在一起。
		predicate = " AND (" + target.Predicate + ")"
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

func DeleteTenantRetentionBatchesTx(
	ctx context.Context,
	tx gdb.TX,
	table string,
	timeColumn string,
	tenantID string,
	cutoff time.Time,
) error {
	for range DatabaseMaintenanceMaxBatches {
		rowsAffected, err := deleteTenantRetentionBatchTx(
			ctx, tx, table, timeColumn, tenantID, cutoff, DatabaseMaintenanceBatchSize,
		)
		if err != nil {
			return err
		}
		if rowsAffected < DatabaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}

func DeleteGlobalRetentionBatchesTx(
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
	for range DatabaseMaintenanceMaxBatches {
		result, err := tx.ExecContext(ctx, query, cutoff, DatabaseMaintenanceBatchSize)
		if err != nil {
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected < DatabaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}

// DeleteInBatchesWithinBudget 反复执行 deleteBatch，直到某一批删除的行数少于 batchSize（已删完）、上下文取消或用完 budget；
// 上下文未取消时至少执行一批。每批由 deleteBatch 自己开一个独立的短事务，批与批之间不持有事务和行锁。
// 返回删除的总行数，以及是否已删完；没删完时由调用方记录告警，剩余数据留到下一轮。写法与任务中心历史数据清理相同。
func DeleteInBatchesWithinBudget(ctx context.Context, batchSize int, budget time.Duration, deleteBatch func() (int64, error)) (int64, bool, error) {
	deadline := time.Now().Add(budget)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, false, err
		}
		deleted, err := deleteBatch()
		if err != nil {
			return total, false, err
		}
		total += deleted
		if deleted < int64(batchSize) {
			return total, true, nil
		}
		if !time.Now().Before(deadline) {
			return total, false, nil
		}
	}
}

// logDeleteBatchSize 是清空、删除登录日志和操作日志时每批覆盖的记录数。每批先按主键顺序取出这么多条候选记录定出主键区间，
// 再只在区间内删除，单条语句扫描和删除的行数与租户日志总量无关，大租户清空时每条语句也能在请求语句超时内完成。
const logDeleteBatchSize = 5000

// logIDRange 是一批日志的主键区间 (After, Through]。
type logIDRange struct {
	After   int64
	Through int64
}

// deleteLogsInIDBatches 按主键从小到大分批删除日志。candidates 返回本次可能删除的记录（已限定租户和主键集合），
// deleteRange 在给定主键区间内删除真正要删除的记录并返回删除行数。
func deleteLogsInIDBatches(candidates func() *gdb.Model, deleteRange func(logIDRange) (int64, error)) (int64, error) {
	var deleted int64
	span := logIDRange{After: math.MinInt64}
	for {
		ids, err := candidates().Where("id > ?", span.After).OrderAsc("id").Limit(logDeleteBatchSize).Array("id")
		if err != nil {
			return deleted, err
		}
		if len(ids) == 0 {
			return deleted, nil
		}
		span.Through = ids[len(ids)-1].Int64()
		affected, err := deleteRange(span)
		if err != nil {
			return deleted, err
		}
		deleted += affected
		if len(ids) < logDeleteBatchSize {
			return deleted, nil
		}
		span.After = span.Through
	}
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

type ExpiredExportTaskArtifact struct {
	Id           int64 `json:"id"`
	AttachmentId int64 `json:"attachment_id"`
}

func ClaimExpiredExportArtifactsTx(ctx context.Context, tx gdb.TX, tenantId string, limit int) ([]ExpiredExportTaskArtifact, error) {
	artifacts := []ExpiredExportTaskArtifact{}
	err := tx.Ctx(ctx).Raw(buildExpiredExportUpdateSQL(), tenantId, normalizeMaintenanceBatchSize(limit)).Scan(&artifacts)
	return artifacts, err
}

func ClearExpiredExportAttachmentTx(ctx context.Context, tx gdb.TX, tenantID string, artifact ExpiredExportTaskArtifact) error {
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

// OrphanGeneratedAttachmentMinAge 是系统生成文件（导出文件）没有被任何导出任务引用、可以判定为孤儿的最短登记时长。
// 导出文件登记后由导出任务随即写入 attachment_id，执行租约 30 分钟，一天足够覆盖任何仍在回写的导出。
const OrphanGeneratedAttachmentMinAge = 24 * time.Hour

// buildOrphanGeneratedAttachmentSQL 锁定登记早于 $2、没有任何导出任务引用的系统生成文件（deleted_by=$3 且未删除）；
// $4 非空时只看这一个文件。
func buildOrphanGeneratedAttachmentSQL() string {
	return `
		SELECT a.id FROM sys_attachment a
		 WHERE a.tenant_id=$1 AND a.deleted_at IS NULL AND a.deleted_by=$3 AND a.created_at<$2
		   AND ($4::bigint IS NULL OR a.id=$4)
		   AND NOT EXISTS (
		       SELECT 1 FROM sys_export_task t
		        WHERE t.tenant_id=a.tenant_id AND t.attachment_id=a.id
		   )
		 ORDER BY a.created_at,a.id
		 FOR UPDATE OF a SKIP LOCKED
		 LIMIT $5
	`
}

func selectOrphanGeneratedAttachmentsTx(ctx context.Context, tx gdb.TX, tenantID string, createdBefore time.Time, attachmentID any, limit int) ([]int64, error) {
	rows, err := tx.Ctx(ctx).GetAll(buildOrphanGeneratedAttachmentSQL(), tenantID, createdBefore, systemAttachmentDeleterID, attachmentID, limit)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row["id"].Int64())
	}
	return ids, nil
}

// ListOrphanGeneratedAttachmentsTx 返回登记早于 createdBefore、没有任何导出任务引用的导出文件，按登记时间从早到晚最多 limit 个。
// 导出文件从登记起就不属于文件管理（列表隐藏、不能删除、不进回收站），只能通过导出任务的 attachment_id 清理；进程在登记和回写之间退出、
// 回写失败后的删除也失败、租约过期重跑覆盖了 attachment_id，都会留下这种文件，持续占用租户存储用量。
func ListOrphanGeneratedAttachmentsTx(ctx context.Context, tx gdb.TX, tenantID string, createdBefore time.Time, limit int) ([]int64, error) {
	return selectOrphanGeneratedAttachmentsTx(ctx, tx, tenantID, createdBefore, nil, normalizeMaintenanceBatchSize(limit))
}

// PurgeOrphanGeneratedAttachmentTx 在事务里锁定并复核文件仍是孤儿，再走与过期导出文件相同的永久删除路径（对象删除后存储用量随之扣回）；
// 文件已被导出任务引用、已删除或正被其他清理处理时跳过。
func PurgeOrphanGeneratedAttachmentTx(ctx context.Context, tx gdb.TX, tenantID string, createdBefore time.Time, attachmentID int64) error {
	ids, err := selectOrphanGeneratedAttachmentsTx(ctx, tx, tenantID, createdBefore, attachmentID, 1)
	if err != nil || len(ids) == 0 {
		return err
	}
	return deleteAttachmentsTx(ctx, tx, tenantID, systemAttachmentDeleterID, ids)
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

func RecoverStaleSmsSendsCron(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-smsservice.SmsSendingRecoveryAge)
	for _, scope := range scopes {
		scope := scope
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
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
	qualified, err := tenancy.TenantQualifiedTable(schemaName, table)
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
	qualified, err := tenancy.TenantQualifiedTable(schemaName, table)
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

func PurgeArchivedTenantsCron(ctx context.Context) error {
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

func listTenantPurgeScopes(ctx context.Context) ([]tenancy.ScopeInfo, error) {
	var scopes []tenancy.ScopeInfo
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
		scopes = []tenancy.ScopeInfo{}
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
		`, tenantId).Scan(&state); err != nil && !dbmodel.IsNoRows(err) {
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

func purgeTenantDataBatch(ctx context.Context, scope tenancy.ScopeInfo) (bool, error) {
	// 租户归档当前是 JSON 数据快照，附件只保存对象定位元数据；这里仅清理数据库记录，
	// 不删除归档恢复仍依赖的 local/S3/MinIO/OSS 对象。
	completed := false
	err := tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var state struct {
			ArchiveStatus string `json:"archive_status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT archive_status FROM public.tenant
			 WHERE id=$1 AND deleted_at IS NOT NULL FOR UPDATE
		`, scope.Id).Scan(&state); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if state.ArchiveStatus != "purging" {
			return nil
		}
		schemaName, err := tenancy.ResolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
		if err != nil {
			return err
		}
		for _, table := range tenancy.TenantScopedTableNames() {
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
	for _, table := range tenancy.TenantScopedTableNames() {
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

func buildTenantOrphanProbeSQL(relation relations.TenantOrphanRelation) (string, error) {
	parentColumn := relation.ParentColumn
	if parentColumn == "" {
		parentColumn = "id"
	}
	for _, identifier := range []string{relation.ChildTable, relation.ChildColumn, relation.ParentTable, parentColumn} {
		if !maintenanceIdentifierPattern.MatchString(identifier) {
			return "", fmt.Errorf("无效的孤儿巡检标识符")
		}
	}
	if !tenancy.IsTenantScopedTable(relation.ChildTable) {
		return "", fmt.Errorf("无效的孤儿巡检子表")
	}
	if !tenancy.IsTenantScopedTable(relation.ParentTable) {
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

func ScanOrphanDataCron(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	found := make([]string, 0)
	relations := relations.TenantOrphanRelations()
	for _, scope := range scopes {
		scope := scope
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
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
