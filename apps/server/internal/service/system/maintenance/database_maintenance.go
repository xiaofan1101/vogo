package maintenance

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	smsservice "vogo/internal/service/sms"
	systemattachment "vogo/internal/service/system/attachment"
	systemopenapi "vogo/internal/service/system/openapi"
)

const (
	DatabaseMaintenanceBatchSize  = 1000
	DatabaseMaintenanceMaxBatches = 10
	smsRecoveryBatchSize          = 500
	tenantPurgeBatchSize          = 1000
	tenantPurgeTenantLimit        = 5
	// tenantPurgeRunBudget 是一次租户归档清除最多连续删批的时间：定时任务执行超时 30 分钟（cron 的 cronRunTimeout），
	// 留 10 分钟给正在删的一批和收尾；没删完的下次接着删。
	tenantPurgeRunBudget = 20 * time.Minute
	// tenantPurgeDeadlineMargin 是调用方给的截止时间之前停止开新批的余量。
	tenantPurgeDeadlineMargin = time.Minute
)

// tenantPurgeKeyColumns 登记主键不是 (tenant_id, id) 的租户表，值是主键里 tenant_id 之后的列。租户清除按主键顺序取一批，
// 走主键索引只读这个租户的行；按 ctid 排序要把这个租户剩下的行全部读出来排序，租户占比大时还会整表扫描、读到别的租户的数据页。
var tenantPurgeKeyColumns = map[string]string{
	"auth_session_version":     "principal_type,principal_id",
	"diagnostic_capture_chunk": "capture_id,seq",
	"log_forward_cursor":       "target_id,log_type",
}

func tenantPurgeOrder(table string) string {
	if columns, ok := tenantPurgeKeyColumns[table]; ok {
		return columns
	}
	return "id"
}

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
}

var globalRetentionTargets = map[string]string{
	"monitor_host_sample": "sampled_at",
}

func buildTenantRetentionDeleteSQL(table, timeColumn string) (string, error) {
	target, ok := tenantRetentionTargets[table]
	if !ok || target.TimeColumn != timeColumn || !maintenanceIdentifierPattern.MatchString(table) ||
		!maintenanceIdentifierPattern.MatchString(timeColumn) {
		return "", inputerror.Internal("maintenance.retention_target_invalid")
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
		return "", inputerror.Internal("maintenance.global_retention_target_invalid")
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

func normalizeMaintenanceBatchSize(limit int) int {
	if limit < 1 {
		return 1
	}
	if limit > 5000 {
		return 5000
	}
	return limit
}

// expiredExportReasonKey 是过期导出任务写进 error 的说明（编码，没有参数），读出时按查看人的语言渲染。
const expiredExportReasonKey = "export.file_expired"

// buildExpiredExportUpdateSQL 把过期的导出任务标为已过期；$3 是写进 error 的说明编码。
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
		       error=$3,text_params='{}',updated_at=NOW()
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
	err := tx.Ctx(ctx).Raw(buildExpiredExportUpdateSQL(), tenantId, normalizeMaintenanceBatchSize(limit), expiredExportReasonKey).Scan(&artifacts)
	return artifacts, err
}

func ClearExpiredExportAttachmentTx(ctx context.Context, tx gdb.TX, tenantID string, artifact ExpiredExportTaskArtifact) error {
	if artifact.Id <= 0 {
		return inputerror.Internal("export.expired_task_id_invalid")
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
		return inputerror.Internal("export.expired_attachment_changed")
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
	rows, err := tx.Ctx(ctx).GetAll(buildOrphanGeneratedAttachmentSQL(), tenantID, createdBefore, systemattachment.SystemAttachmentDeleterID, attachmentID, limit)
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
	return systemattachment.DeleteAttachmentsTx(ctx, tx, tenantID, systemattachment.SystemAttachmentDeleterID, ids)
}

// smsRecoveryReasonKey 是发送结果超时未确认的短信写进 error 的说明（编码，没有参数），短信记录读出时按查看人的语言渲染。
const smsRecoveryReasonKey = "sms.send_result_timeout_unconfirmed"

// buildSmsRecoverySQL 把超时仍在发送中的短信标为结果未知；$4 是写进 error 的说明编码。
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
		   SET status='unknown',error=$4,text_params='{}',finished_at=NOW()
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
			_, err := tx.ExecContext(ctx, buildSmsRecoverySQL(), scope.Id, cutoff, smsRecoveryBatchSize, smsRecoveryReasonKey)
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
	"tenant_renewal_record",
	"tenant_refund",
	"tenant_invoice",
	"tenant_contract",
	"tenant_payment",
	"tenant_order",
}

// tenantPurgePublicChildReferences 是清理平台表时要等子记录先删完的父表：键是父表，值是引用它的子表列（「子表.列」，
// 列存父记录的 id，同租户）。租户清理分批删、每批每张表最多删 tenantPurgeBatchSize 行，父记录先删完会让还没删到的子记录在
// 平台表孤儿巡检（publicOrphanRelationQueries）里报成孤儿，所以父记录只在没有子记录引用时删除。巡检里两端都在
// tenantPurgePublicTables 的关系都要列在这里（单元测试核对）。
var tenantPurgePublicChildReferences = map[string][]string{
	"tenant_order": {"tenant_contract.order_id", "tenant_invoice.order_id", "tenant_payment.order_id", "tenant_refund.order_id"},
}

var tenantPurgePublicTableSet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(tenantPurgePublicTables))
	for _, table := range tenantPurgePublicTables {
		result[table] = struct{}{}
	}
	return result
}()

func buildTenantPurgeDeleteSQL(table string) (string, error) {
	qualified, err := tenancy.TenantQualifiedTable(table)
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
			 ORDER BY %s
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		DELETE FROM %s target USING victims
		 WHERE target.ctid=victims.ctid
	`, qualified, tenantPurgeOrder(table), qualified), nil
}

func buildPublicTenantPurgeDeleteSQL(table string) (string, error) {
	if _, ok := tenantPurgePublicTableSet[table]; !ok || !maintenanceIdentifierPattern.MatchString(table) {
		return "", inputerror.Internal("maintenance.purge_target_invalid")
	}
	childGuard := ""
	for _, reference := range tenantPurgePublicChildReferences[table] {
		child, column, ok := strings.Cut(reference, ".")
		if _, purged := tenantPurgePublicTableSet[child]; !ok || !purged || !maintenanceIdentifierPattern.MatchString(column) {
			return "", inputerror.Internal("maintenance.purge_target_invalid")
		}
		childGuard += fmt.Sprintf(`
			   AND NOT EXISTS (
			       SELECT 1 FROM public.%s child
			        WHERE child.tenant_id=candidate.tenant_id AND child.%s=candidate.id
			   )`, child, column)
	}
	qualified := "public." + table
	return fmt.Sprintf(`
		WITH victims AS (
			SELECT candidate.ctid FROM %s candidate
			 WHERE candidate.tenant_id=$1
			   AND EXISTS (
			       SELECT 1 FROM public.tenant lifecycle
			        WHERE lifecycle.id=$1
			          AND lifecycle.deleted_at IS NOT NULL
			          AND lifecycle.archive_status='purging'
			          AND lifecycle.purge_after<=NOW()
			   )%s
			 FOR UPDATE OF candidate SKIP LOCKED
			 LIMIT $2
		)
		DELETE FROM %s target USING victims
		 WHERE target.ctid=victims.ctid
	`, qualified, childGuard, qualified), nil
}

func buildTenantPurgeExistsSQL(table string) (string, error) {
	qualified, err := tenancy.TenantQualifiedTable(table)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE tenant_id=$1 LIMIT 1)", qualified), nil
}

func buildPublicTenantPurgeExistsSQL(table string) (string, error) {
	if _, ok := tenantPurgePublicTableSet[table]; !ok || !maintenanceIdentifierPattern.MatchString(table) {
		return "", inputerror.Internal("maintenance.purge_target_invalid")
	}
	return fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM public.%s WHERE tenant_id=$1 LIMIT 1)", table), nil
}

// PurgeArchivedTenantsCron 认领到期的归档租户，在时间上限（tenantPurgeRunBudget）内轮流给每个租户删一批，
// 直到删完、某个租户一批里删不动了（行被别的事务锁着，下次再删）或时间用完；没删完的下次接着删。
func PurgeArchivedTenantsCron(ctx context.Context) error {
	scopes, err := listTenantPurgeScopes(ctx)
	if err != nil {
		return err
	}
	pending := make([]tenancy.ScopeInfo, 0, len(scopes))
	for _, scope := range scopes {
		claimed, err := ClaimTenantPurge(ctx, scope.Id)
		if err != nil {
			return inputerror.Wrap(err, "maintenance.purge_claim_failed", i18n.Params{"tenant": scope.Id})
		}
		if claimed {
			pending = append(pending, scope)
		}
	}
	stopAt := tenantPurgeStopAt(ctx, time.Now())
	for len(pending) > 0 && time.Now().Before(stopAt) {
		next := make([]tenancy.ScopeInfo, 0, len(pending))
		for _, scope := range pending {
			if !time.Now().Before(stopAt) {
				break
			}
			completed, deleted, err := purgeTenantDataBatch(ctx, scope)
			if err != nil {
				return inputerror.Wrap(err, "maintenance.purge_failed", i18n.Params{"tenant": scope.Id})
			}
			if !completed && deleted > 0 {
				next = append(next, scope)
			}
		}
		pending = next
	}
	return nil
}

// tenantPurgeStopAt 是不再开新批的时间：从现在起 tenantPurgeRunBudget，调用方给了更早的截止时间时提前 tenantPurgeDeadlineMargin。
func tenantPurgeStopAt(ctx context.Context, now time.Time) time.Time {
	stopAt := now.Add(tenantPurgeRunBudget)
	if deadline, ok := ctx.Deadline(); ok && deadline.Add(-tenantPurgeDeadlineMargin).Before(stopAt) {
		return deadline.Add(-tenantPurgeDeadlineMargin)
	}
	return stopAt
}

func listTenantPurgeScopes(ctx context.Context) ([]tenancy.ScopeInfo, error) {
	var scopes []tenancy.ScopeInfo
	err := g.DB().Ctx(ctx).Raw(`
		SELECT tenant.id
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

func ClaimTenantPurge(ctx context.Context, tenantId string) (bool, error) {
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
		`, tenantId).Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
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

// PurgeTenantDataBatch 给一个正在清除的租户删一批：每张表最多删 tenantPurgeBatchSize 行，删完时把租户标成已清除。
func PurgeTenantDataBatch(ctx context.Context, scope tenancy.ScopeInfo) (bool, error) {
	completed, _, err := purgeTenantDataBatch(ctx, scope)
	return completed, err
}

// purgeTenantDataBatch 同 PurgeTenantDataBatch，另外返回这一批删了多少行。
func purgeTenantDataBatch(ctx context.Context, scope tenancy.ScopeInfo) (bool, int64, error) {
	// 租户归档当前是 JSON 数据快照，附件只保存对象定位元数据；这里仅清理数据库记录，
	// 不删除归档恢复仍依赖的 local/S3/MinIO/OSS 对象。
	completed := false
	var deleted int64
	err := tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var state struct {
			ArchiveStatus string `json:"archive_status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT archive_status FROM public.tenant
			 WHERE id=$1 AND deleted_at IS NOT NULL FOR UPDATE
		`, scope.Id).Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if state.ArchiveStatus != "purging" {
			return nil
		}
		for _, table := range tenancy.TenantScopedTableNames() {
			query, err := buildTenantPurgeDeleteSQL(table)
			if err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, query, scope.Id, tenantPurgeBatchSize)
			if err != nil {
				return err
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return err
			}
			deleted += rows
		}
		for _, table := range tenantPurgePublicTables {
			query, err := buildPublicTenantPurgeDeleteSQL(table)
			if err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, query, scope.Id, tenantPurgeBatchSize)
			if err != nil {
				return err
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return err
			}
			deleted += rows
		}
		remaining, err := tenantPurgeHasRemainingRowsTx(ctx, tx, scope.Id)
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
	return completed, deleted, err
}

func tenantPurgeHasRemainingRowsTx(ctx context.Context, tx gdb.TX, tenantId string) (bool, error) {
	for _, table := range tenancy.TenantScopedTableNames() {
		query, err := buildTenantPurgeExistsSQL(table)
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
			return "", inputerror.Internal("maintenance.orphan_identifier_invalid")
		}
	}
	if !tenancy.IsTenantScopedTable(relation.ChildTable) {
		return "", inputerror.Internal("maintenance.orphan_child_invalid")
	}
	if !tenancy.IsTenantScopedTable(relation.ParentTable) {
		return "", inputerror.Internal("maintenance.orphan_parent_invalid")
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
	for _, scope := range scopes {
		tenantFound, err := ScanTenantOrphans(ctx, scope.Id)
		if err != nil {
			return err
		}
		found = append(found, tenantFound...)
	}
	publicFound, err := ScanPublicOrphans(ctx, "")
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
	return inputerror.Internal("maintenance.orphans_found", i18n.Params{"count": len(found), "items": strings.Join(reported, ", ")})
}

// ScanTenantOrphans 巡检一个租户：租户内登记的引用关系（relations.TenantOrphanRelations）和受管接口定位记录，
// 返回报出的各项（「租户:子表.列->父表=条数」），没有孤儿时返回空。定时巡检对每个未删除的租户调用它。
func ScanTenantOrphans(ctx context.Context, tenantID string) ([]string, error) {
	found := make([]string, 0)
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, relation := range relations.TenantOrphanRelations() {
			query, err := buildTenantOrphanProbeSQL(relation)
			if err != nil {
				return err
			}
			value, err := tx.Ctx(ctx).Raw(query, tenantID, systemopenapi.OrphanScanRowLimit).Value()
			if err != nil {
				return err
			}
			if count := value.Int64(); count > 0 {
				found = append(found, tenantID+":"+relation.ChildTable+"."+relation.ChildColumn+"->"+relation.ParentTable+"="+systemopenapi.FormatOrphanCount(count))
			}
		}
		locators, err := systemopenapi.ScanManagedAPILocatorsTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		found = append(found, locators...)
		return nil
	})
	return found, err
}

// publicOrphanRelationQueries 是平台表里的引用关系巡检语句：$1 是条数上限，$2 是租户（空字符串表示全部租户）。
var publicOrphanRelationQueries = map[string]string{
	"tenant.package_id->tenant_package":       `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant child LEFT JOIN public.tenant_package parent ON parent.id=child.package_id AND parent.deleted_at IS NULL WHERE child.deleted_at IS NULL AND child.package_id IS NOT NULL AND ($2::text='' OR child.id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_order.tenant_id->tenant":          `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_order child LEFT JOIN public.tenant parent ON parent.id=child.tenant_id WHERE child.deleted_at IS NULL AND ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_order.package_id->tenant_package": `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_order child LEFT JOIN public.tenant_package parent ON parent.id=child.package_id AND parent.deleted_at IS NULL WHERE child.deleted_at IS NULL AND ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_payment.order_id->tenant_order":   `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_payment child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_refund.order_id->tenant_order":    `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_refund child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_invoice.order_id->tenant_order":   `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_invoice child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE child.deleted_at IS NULL AND ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
	"tenant_contract.order_id->tenant_order":  `SELECT COUNT(*) FROM (SELECT 1 FROM public.tenant_contract child LEFT JOIN public.tenant_order parent ON parent.id=child.order_id AND parent.tenant_id=child.tenant_id WHERE child.deleted_at IS NULL AND ($2::text='' OR child.tenant_id=$2) AND parent.id IS NULL LIMIT $1) orphan_rows`,
}

// ScanPublicOrphans 巡检平台表里的引用关系，返回报出的各项（「public:子表.列->父表=条数」）；tenantID 非空时只看这个租户的记录。
func ScanPublicOrphans(ctx context.Context, tenantID string) ([]string, error) {
	names := make([]string, 0, len(publicOrphanRelationQueries))
	for name := range publicOrphanRelationQueries {
		names = append(names, name)
	}
	sort.Strings(names)
	found := make([]string, 0)
	for _, name := range names {
		value, err := g.DB().Ctx(ctx).Raw(publicOrphanRelationQueries[name], systemopenapi.OrphanScanRowLimit, tenantID).Value()
		if err != nil {
			return nil, err
		}
		if count := value.Int64(); count > 0 {
			found = append(found, "public:"+name+"="+systemopenapi.FormatOrphanCount(count))
		}
	}
	return found, nil
}
