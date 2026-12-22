package attachment

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

type attachmentDeleteQueueItem struct {
	Id      int64  `json:"id"`
	Driver  string `json:"driver"`
	Path    string `json:"path"`
	Url     string `json:"url"`
	Status  string `json:"status"`
	Locator AttachmentObjectLocator
	LeaseAt *gtime.Time
}

// ProcessDeleteQueue 使用短事务逐项抢占，远端 HTTP/本地文件删除在事务外执行。
func (s *Service) ProcessDeleteQueue(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		for processed := 0; processed < 50; processed++ {
			item, found, claimed, err := s.ClaimAttachmentDeleteQueueItem(ctx, scope.Id)
			if err != nil {
				return err
			}
			if !found {
				break
			}
			if !claimed {
				continue
			}
			deleteErr := DeleteAttachmentObjectByLocatorOutsideTransaction(ctx, scope.Id, item.Locator)
			if err := s.finishAttachmentDeleteQueueItem(ctx, scope.Id, item.Id, item.LeaseAt, deleteErr); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) ClaimAttachmentDeleteQueueItem(ctx context.Context, tenantId string) (item attachmentDeleteQueueItem, found bool, claimed bool, err error) {
	err = WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Fields("id, driver, path, url, status").
			Where(do.SysAttachmentDeleteQueue{TenantId: tenantId}).
			Where(
				"status = ? OR (status = ? AND created_at <= ?) OR (status = ? AND processed_at <= ?)",
				attachmentQueueStatusPending,
				attachmentQueueStatusProvisioning,
				gtime.Now().Add(-attachmentProvisioningStaleAfter),
				attachmentQueueStatusProcessing,
				gtime.Now().Add(-attachmentDeleteLeaseDuration),
			).
			Order("created_at ASC").
			Limit(1).
			LockUpdateSkipLocked().
			Scan(&item); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if item.Id == 0 {
			return nil
		}
		found = true
		// 过期的上传中记录（上传超过 attachmentProvisioningStaleAfter 或进程中途退出）一定没有登记附件：登记附件和把记录标为完成在
		// 同一个事务里（finalizeAttachmentUploadTx），所以直接按补偿处理，删除可能已写入的对象。
		locator, locatorErr := AttachmentLocatorFromSnapshot(item.Url, item.Driver, item.Path)
		if locatorErr != nil {
			_, updateErr := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId}).
				Data(attachmentDeleteQueueFailure(ctx, do.SysAttachmentDeleteQueue{Status: "failed", ProcessedAt: gtime.Now()}, locatorErr)).
				Update()
			return updateErr
		}
		locatorSnapshot, err := EncodeAttachmentObjectLocator(locator)
		if err != nil {
			return err
		}
		leaseAt := gtime.Now()
		result, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId}).
			Data(do.SysAttachmentDeleteQueue{
				Driver:      locator.Driver,
				Path:        locator.Path,
				Url:         locatorSnapshot,
				Status:      attachmentQueueStatusProcessing,
				ProcessedAt: leaseAt,
			}).
			Update()
		if err != nil {
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		claimed = rowsAffected == 1
		item.Locator = locator
		item.LeaseAt = leaseAt
		return nil
	})
	return
}

func (s *Service) finishAttachmentDeleteQueueItem(ctx context.Context, tenantId string, queueId int64, leaseAt *gtime.Time, deleteErr error) error {
	return WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		data := do.SysAttachmentDeleteQueue{ProcessedAt: gtime.Now(), Status: AttachmentQueueStatusDone, Error: "", TextParams: i18n.ParamsJSON(nil)}
		if deleteErr != nil {
			data = attachmentDeleteQueueFailure(ctx, do.SysAttachmentDeleteQueue{ProcessedAt: gtime.Now(),
				Status:     gdb.Raw("CASE WHEN retry_count >= 4 THEN 'failed' ELSE 'processing' END"),
				RetryCount: gdb.Raw("retry_count + 1")}, deleteErr)
		}
		result, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId, Status: attachmentQueueStatusProcessing}).
			Where("processed_at", leaseAt).
			Data(data).
			Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return nil
		}
		if deleteErr == nil {
			return finalizeAttachmentPurgeTx(ctx, tx, tenantId, queueId)
		}
		return nil
	})
}

// Delete 删除附件
func (s *Service) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID

	for _, id := range ids {
		if err := systemaccess.CheckCreatorDataScopeAccess(ctx, "sys_attachment", "a", id); err != nil {
			return err
		}
	}
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return softDeleteAttachmentsRetainingObjectsTx(ctx, tx, ids)
	})
}

// DeleteGeneratedForTenant 幂等删除系统生成附件，供已完成租户校验的内部任务清理使用。
func (s *Service) DeleteGeneratedForTenant(ctx context.Context, tenantId string, ids []int64) error {
	if strings.TrimSpace(tenantId) == "" {
		return inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return DeleteAttachmentsTx(ctx, tx, tenantId, SystemAttachmentDeleterID, ids)
	})
}

// SoftDeleteUnreferencedForTenant 软删除一个不再被任何记录引用的附件（会员注销后清理头像使用）：进回收站，文件保留，
// 管理员可以恢复或永久删除。deleted_by 留空：这是系统代会员删除的，不记在某个管理员名下；也不能记为 0，0 表示系统生成的文件，不进回收站。
// 仍有记录引用（其他会员头像、图库、合同、发票等）或附件已不存在时返回错误、不删除。
func (s *Service) SoftDeleteUnreferencedForTenant(ctx context.Context, tenantId string, id int64) error {
	if strings.TrimSpace(tenantId) == "" {
		return inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantId})
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", id); err != nil {
			return err
		}
		if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).Delete()); err != nil {
			return err
		}
		return recordAttachmentLiveChangeTx(ctx, tx, tenantId, id, -1)
	})
}

// SystemAttachmentDeleterID 标识系统生成的文件（导出文件）：登记时就记在 deleted_by 上，系统清理到期或失败的导出文件时
// 也记录它。这类文件只能由导出任务复核后下载，不出现在文件管理里，也不进回收站。
const SystemAttachmentDeleterID int64 = 0

// systemGeneratedAttachmentExcludedSQL 排除系统生成文件的列表条件；普通附件未删除时 deleted_by 为空。
const systemGeneratedAttachmentExcludedSQL = "a.deleted_by IS DISTINCT FROM ?"

// denySystemGeneratedAttachmentTx 拒绝文件管理操作系统生成的文件；导出文件只能在导出任务里下载。
func denySystemGeneratedAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) error {
	count, err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Where(do.SysAttachment{TenantId: tenantId, Id: id, DeletedBy: SystemAttachmentDeleterID}).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return fieldpolicy.Denied()
	}
	return nil
}

// IsSystemDeletedAttachmentTx 判断附件是否由系统清理删除。系统生成的文件不进回收站：撤回它的永久删除或恢复它，
// 都会让导出文件出现在文件管理里，绕过只由提交人下载和字段权限的限制。
func IsSystemDeletedAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, attachmentId int64) (bool, error) {
	count, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
		Where(do.SysAttachment{TenantId: tenantId, Id: attachmentId, DeletedBy: SystemAttachmentDeleterID}).
		WhereNotNull("deleted_at").Count()
	return count > 0, err
}

func DeleteAttachmentsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, ids []int64) error {
	for _, id := range positiveUniqueAttachmentIDs(ids) {
		var item struct {
			Id       int64  `json:"id"`
			TenantId string `json:"tenant_id"`
			Driver   string `json:"driver"`
			Path     string `json:"path"`
			Url      string `json:"url"`
		}
		if err := dao.SysAttachment.Ctx(ctx).TX(tx).
			Fields("id, tenant_id, driver, path, url").
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Scan(&item); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if item.Id == 0 {
			continue
		}
		var queueItem struct {
			Id  int64  `json:"id"`
			Url string `json:"url"`
		}
		if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Fields("id, url").
			Where(do.SysAttachmentDeleteQueue{TenantId: tenantId, AttachmentId: item.Id}).
			Order("created_at DESC").
			Limit(1).
			Scan(&queueItem); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		locator, locatorErr := AttachmentLocatorFromSnapshot(queueItem.Url, item.Driver, item.Path)
		if locatorErr != nil {
			return locatorErr
		}
		locatorSnapshot, err := EncodeAttachmentObjectLocator(locator)
		if err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Data(do.SysAttachment{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		deleted, err := dao.SysAttachment.Ctx(ctx).TX(tx).
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Delete()
		if err != nil {
			return err
		}
		if affected, err := deleted.RowsAffected(); err != nil {
			return err
		} else if affected > 0 {
			if err := recordAttachmentLiveChangeTx(ctx, tx, tenantId, id, -1); err != nil {
				return err
			}
		}
		// 系统生成的文件不进回收站：直接申请永久删除，对象删除后元数据随之清除；等待时间从这次清理算起。
		queueData := do.SysAttachmentDeleteQueue{
			Driver:         locator.Driver,
			Path:           locator.Path,
			Url:            locatorSnapshot,
			Status:         attachmentQueueStatusPending,
			Error:          "",
			RetryCount:     0,
			PurgeRequested: true,
			QueuedAt:       gtime.Now(),
		}
		// 每个附件上传完成时就有一条队列记录（存储定位快照，见 finalizeAttachmentUploadTx；迁移存储时补写），
		// 没有这条记录时上面解析快照已经报错返回，这里只更新它。
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: queueItem.Id, TenantId: tenantId, AttachmentId: item.Id}).
			Data(queueData).
			Update(); err != nil {
			return err
		}
	}
	return nil
}

// attachmentDeleteQueueError 返回在业务队列里展示的简短原因（编码和参数），读出时按查看人的语言渲染。队列对租户可见，
// 只按报错的编码分类、带上存储服务的 HTTP 状态码；存储服务的原始响应（AccessKeyId、桶地址）和本地路径只写服务端日志。
func attachmentDeleteQueueError(ctx context.Context, err error) i18n.Message {
	if err == nil {
		return i18n.Message{}
	}
	g.Log().Warningf(ctx, "附件清理失败 error=%s", safelog.DiagnosticError(err))
	if message, ok := inputerror.Message(err); ok {
		switch message.Key {
		case "storage.object_delete_rejected":
			return i18n.M("attachment.delete_queue_storage_rejected", i18n.Params{"status": message.Params["status"]})
		case "attachment.local_delete_failed":
			return i18n.M("attachment.delete_queue_local_failed")
		}
	}
	return i18n.M("attachment.delete_queue_failed")
}

// attachmentDeleteQueueFailure 在删除队列要写入的数据上附上失败原因的编码和参数。
func attachmentDeleteQueueFailure(ctx context.Context, data do.SysAttachmentDeleteQueue, err error) do.SysAttachmentDeleteQueue {
	reason := attachmentDeleteQueueError(ctx, err)
	data.Error = reason.Key
	data.TextParams = i18n.ParamsJSON(reason.Params)
	return data
}

func deleteLocalAttachmentObject(path, uploadRoot string) error {
	if strings.TrimSpace(uploadRoot) == "" {
		return inputerror.New(consts.CodeParamInvalid, "storage.local_path_required")
	}
	rootPath, err := CanonicalAttachmentPath(uploadRoot)
	if err != nil {
		return inputerror.Wrap(err, "attachment.local_root_resolve_failed")
	}
	if filepath.Dir(rootPath) == rootPath {
		return inputerror.New(consts.CodeParamInvalid, "storage.local_root_forbidden")
	}
	targetPath, err := CanonicalAttachmentPath(path)
	if err != nil {
		return inputerror.Wrap(err, "attachment.local_path_resolve_failed")
	}
	relativePath, err := filepath.Rel(rootPath, targetPath)
	if err != nil {
		return inputerror.Wrap(err, "attachment.local_path_check_failed")
	}
	if relativePath == "." || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return inputerror.New(consts.CodeParamInvalid, "attachment.local_path_outside_root")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return inputerror.Wrap(err, "attachment.local_delete_failed")
	}
	return nil
}
