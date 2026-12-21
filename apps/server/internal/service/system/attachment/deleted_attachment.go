package attachment

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
)

func EnsureAttachmentQuotaAvailableTx(ctx context.Context, tx gdb.TX, tenantID string, size int64) error {
	tenant, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantID}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if tenant.IsEmpty() {
		return inputerror.Invalid("attachment.tenant_unavailable")
	}
	return tenantRuntimeSvc.EnsureQuotaAvailable(ctx, tenantID, "max_storage", bytesToMegabytes(size))
}

func softDeleteAttachmentsRetainingObjectsTx(ctx context.Context, tx gdb.TX, ids []int64) error {
	for _, id := range ids {
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", id); err != nil {
			return err
		}
		if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
			return err
		}
		root := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: bizctx.TenantID(ctx), Id: id})
		if _, err := root.Data(do.SysAttachment{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
			return err
		}
		deleted, err := root.Delete()
		if err != nil {
			return err
		}
		if affected, err := deleted.RowsAffected(); err != nil {
			return err
		} else if affected > 0 {
			if err := recordAttachmentLiveChangeTx(ctx, tx, bizctx.TenantID(ctx), id, -1); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateAttachmentPublicReferencesTx(ctx context.Context, tx gdb.TX, id int64) error {
	for _, query := range []*gdb.Model{pgmodel.PublicTX(ctx, tx, dao.TenantContract), pgmodel.PublicTX(ctx, tx, dao.TenantInvoice)} {
		// 附件编号全局唯一；平台上传的合同、发票文件挂在客户租户的记录上，所以只按附件编号查。
		found, err := query.Unscoped().Where("attachment_id", id).Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("attachment.referenced")
		}
	}
	return nil
}

func RequestAttachmentPurgeTx(ctx context.Context, tx gdb.TX, id int64) error {
	if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
		return err
	}
	queue := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: id})
	row, err := queue.Fields("id,status,purge_requested,url,driver,path").Order("id DESC").Limit(1).LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("attachment.purge_locator_missing")
	}
	if _, err := AttachmentLocatorFromSnapshot(row["url"].String(), row["driver"].String(), row["path"].String()); err != nil {
		return inputerror.Invalid("attachment.file_locator_invalid")
	}
	if row["purge_requested"].Bool() && (row["status"].String() == attachmentQueueStatusPending || row["status"].String() == attachmentQueueStatusProcessing) {
		return nil
	}
	data := do.SysAttachmentDeleteQueue{PurgeRequested: true, Status: attachmentQueueStatusPending, RetryCount: 0, Error: ""}
	// 已结束的记录重新排队，从现在开始计算等待时间；仍在等待或处理中的保持原起点。
	switch row["status"].String() {
	case attachmentQueueStatusPending, attachmentQueueStatusProvisioning, attachmentQueueStatusProcessing:
	default:
		data.QueuedAt = gtime.Now()
	}
	_, err = queue.Where("id", row["id"].Int64()).Data(data).Update()
	return err
}

func finalizeAttachmentPurgeTx(ctx context.Context, tx gdb.TX, tenantID string, queueID int64) error {
	row, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID, Id: queueID, PurgeRequested: true, Status: AttachmentQueueStatusDone}).Fields("attachment_id").One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return nil
	}
	id := row["attachment_id"].Int64()
	// Queue owns the immutable locator until object deletion is confirmed.
	state, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).Fields("id,deleted_at,storage_config_id,size").LockUpdate().One()
	if err != nil {
		return err
	}
	if !state.IsEmpty() && state["deleted_at"].IsNil() {
		return inputerror.Invalid("attachment.state_changed")
	}
	root := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).WhereNotNull("deleted_at")
	purged, err := root.Delete()
	if err != nil {
		return err
	}
	if affected, err := purged.RowsAffected(); err != nil {
		return err
	} else if affected > 0 {
		// 回收站里的文件只占大小、不算未删除数：永久删除只减行数和大小。
		if err := adjustAttachmentUsageTx(ctx, tx, tenantID, state["storage_config_id"].Int64(), attachmentUsageDelta{files: -1, size: -state["size"].Int64()}); err != nil {
			return err
		}
	}
	return queueAttachmentHistoryCleanupTx(ctx, tx, tenantID, id, queueID)
}

// queueAttachmentHistoryCleanupTx 永久删除完成后处理附件的其他定位记录：迁移存储会在源存储留下副本，
// 这些位置重新排队清理（不再关联永久删除），与已删除对象相同位置的记录直接移除。附件记录已删除，重新排队的记录
// 同时清掉附件编号，不留下指向已删除附件的记录（队列记录自带定位快照，处理和按保留期清理都不需要附件记录）。
func queueAttachmentHistoryCleanupTx(ctx context.Context, tx gdb.TX, tenantID string, attachmentID, purgedQueueID int64) error {
	queue := func() *gdb.Model {
		return dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID, AttachmentId: attachmentID})
	}
	rows, err := queue().Fields("id,url").OrderAsc("id").LockUpdate().All()
	if err != nil {
		return err
	}
	cleaned := map[string]bool{}
	for _, row := range rows {
		if row["id"].Int64() == purgedQueueID {
			cleaned[row["url"].String()] = true
		}
	}
	for _, row := range rows {
		id, locator := row["id"].Int64(), row["url"].String()
		if cleaned[locator] {
			if _, err := queue().Where("id", id).Delete(); err != nil {
				return err
			}
			continue
		}
		cleaned[locator] = true
		if _, err := queue().Where("id", id).Data(do.SysAttachmentDeleteQueue{
			AttachmentId: 0, Status: attachmentQueueStatusPending, PurgeRequested: false, RetryCount: 0, Error: "", QueuedAt: gtime.Now(),
		}).Update(); err != nil {
			return err
		}
	}
	return nil
}
