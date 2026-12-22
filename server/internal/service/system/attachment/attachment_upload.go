package attachment

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemcsvio "vogo/internal/service/system/csvio"
	"vogo/utility/snowflake"
)

// Upload 上传附件（保存元数据）
func (s *Service) Upload(ctx context.Context, input *model.AttachmentUploadInput) (int64, error) {
	if err := validateAttachmentUploadRequest(input); err != nil {
		return 0, err
	}
	return s.storeAttachmentSource(ctx, multipartAttachmentUploadSource(input))
}

// StoreGeneratedCSV 将服务端生成的 CSV 保存到统一附件存储，避免把大文件写进业务表。
func (s *Service) StoreGeneratedCSV(ctx context.Context, download *systemcsvio.CSVDownload, size int64, fileName string) (int64, error) {
	if download == nil || size < 0 || strings.TrimSpace(fileName) == "" {
		return 0, inputerror.New(consts.CodeParamInvalid, "export.file_invalid")
	}
	source := AttachmentUploadSource{
		Name: fileName, Size: size, MimeType: "text/csv; charset=utf-8", GeneratedByServer: true,
		Open: func() (io.ReadCloser, error) {
			return os.Open(download.Path)
		},
	}
	return s.storeAttachmentSource(ctx, source)
}

func (s *Service) storeAttachmentSource(ctx context.Context, source AttachmentUploadSource) (int64, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	if strings.TrimSpace(tenantId) == "" || source.Open == nil || source.Size < 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "attachment.storage_params_invalid")
	}
	if err := s.tenantRuntimeSvc.EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(source.Size)); err != nil {
		return 0, err
	}
	if !source.GeneratedByServer {
		mimeType, err := sniffAttachmentSource(source)
		if err != nil {
			return 0, err
		}
		source.MimeType = mimeType
	}
	storage, err := DefaultStorageConfig(ctx)
	if err != nil {
		return 0, err
	}
	driver, err := AttachmentDriverFor(storage)
	if err != nil {
		return 0, err
	}
	id := snowflake.GenID()
	object, locator, err := driver.Plan(ctx, tenantId, id, source)
	if err != nil {
		return 0, err
	}
	// 大小、后缀等校验通过后、写入任何存储之前扫描病毒，被拒绝的文件不会落盘或写入对象存储。
	if err := s.scanUploadedSource(ctx, source); err != nil {
		return 0, err
	}
	locatorSnapshot, err := EncodeAttachmentObjectLocator(locator)
	if err != nil {
		return 0, err
	}
	queueId := snowflake.GenID()
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return insertProvisioningQueueRowTx(ctx, tx, tenantId, queueId, locator, locatorSnapshot)
	}); err != nil {
		return 0, err
	}
	if err := driver.Save(ctx, object, locator, source); err != nil {
		if markErr := markAttachmentCompensationPending(ctx, tenantId, queueId, err); markErr != nil {
			g.Log().Warningf(ctx, "附件上传失败后补偿队列激活失败 error=%s", safelog.DiagnosticError(markErr))
		}
		return 0, err
	}

	err = WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return finalizeAttachmentUploadTx(ctx, tx, tenantId, queueId, storage, newStoredAttachmentRow(tenantId, id, userId, storage.Id, object, source.GeneratedByServer), object.Size)
	})
	if err != nil {
		if errors.Is(err, errAttachmentUploadReclaimed) {
			queueReclaimedUploadCleanup(ctx, tenantId, locator)
		} else if markErr := markAttachmentCompensationPending(ctx, tenantId, queueId, err); markErr != nil {
			g.Log().Warningf(ctx, "附件元数据写入失败后补偿队列激活失败 error=%s", safelog.DiagnosticError(markErr))
		}
		return 0, err
	}
	if err := s.tenantRuntimeSvc.NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
		g.Log().Warningf(ctx, "生成存储配额通知失败 error=%s", safelog.DiagnosticError(err))
	}
	return id, nil
}

// newStoredAttachmentRow 返回登记一个已写入存储的文件所用的附件记录。系统生成的文件（导出文件）在登记时就把
// deleted_by 记为 SystemAttachmentDeleterID：从这一刻起它就不属于文件管理，不依赖导出任务随后写入 attachment_id。
func newStoredAttachmentRow(tenantId string, id, userId, storageConfigId int64, object *StoredAttachmentObject, generatedByServer bool) do.SysAttachment {
	var generatedMarker any
	if generatedByServer {
		generatedMarker = SystemAttachmentDeleterID
	}
	return do.SysAttachment{
		Id:        id,
		TenantId:  tenantId,
		Name:      object.Name,
		Url:       object.Url,
		Size:      object.Size,
		Ext:       object.Ext,
		MimeType:  object.MimeType,
		Driver:    object.Driver,
		Path:      object.Path,
		CreatedBy: userId,
		DeletedBy: generatedMarker,

		StorageConfigId: storageConfigId,
	}
}

// errAttachmentUploadReclaimed 表示上传耗时过长，上传中的记录已被清理任务当作中断领走（对象可能已删除）。
var errAttachmentUploadReclaimed = inputerror.Invalid("upload.reclaimed")

// queueReclaimedUploadCleanup 在上传写完、登记时才发现上传中的记录已被清理任务领走时，为写出的对象另登记一条待删除记录。
// 领走时对象可能还没写出（删了个空）或写了一半，上传随后写完的对象既没有附件记录、也没有待删除记录，会一直留在存储里。
// 另登记一条而不是改回领走的那条：领走的那条可能还在删除中（租约）、已完成、已失败或已按保留期删除，新记录与它互不影响；
// 对象已被删掉时再删一次是空操作。登记失败只记日志，与其他补偿失败一样。
func queueReclaimedUploadCleanup(ctx context.Context, tenantId string, locator AttachmentObjectLocator) {
	snapshot, err := EncodeAttachmentObjectLocator(locator)
	if err == nil {
		err = WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(attachmentDeleteQueueFailure(ctx, do.SysAttachmentDeleteQueue{
				Id: snowflake.GenID(), TenantId: tenantId, AttachmentId: 0, Driver: locator.Driver, Path: locator.Path, Url: snapshot,
				Status: attachmentQueueStatusPending, QueuedAt: gtime.Now(),
			}, errAttachmentUploadReclaimed)).Insert()
			return err
		})
	}
	if err != nil {
		g.Log().Warningf(ctx, "上传被回收后登记对象清理失败 error=%s", safelog.DiagnosticError(err))
	}
}

// insertProvisioningQueueRowTx 在写入存储之前登记上传中的记录（定位快照）：上传失败、登记失败或进程中途退出时，
// 删除队列按它删除已写入的对象。附件这时还没有登记，记录不带附件编号（attachment_id 为 0）：带着还不存在的附件编号，
// 孤儿巡检会把上传中的记录报成指向不存在附件的孤儿。登记成功时 finalizeAttachmentUploadTx 在同一个事务里写上附件编号。
func insertProvisioningQueueRowTx(ctx context.Context, tx gdb.TX, tenantId string, queueId int64, locator AttachmentObjectLocator, snapshot string) error {
	_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
		Id: queueId, TenantId: tenantId, AttachmentId: 0, Driver: locator.Driver, Path: locator.Path, Url: snapshot, Status: attachmentQueueStatusProvisioning,
	}).Insert()
	return err
}

// finalizeAttachmentUploadTx 登记上传完成的附件，并把上传中的记录标为完成、写上附件编号（之后它是这个附件的存储定位快照）。
// 先锁住并核对记录仍是上传中，已被清理任务领走时本次上传作废，不登记指向已删除对象的附件。
func finalizeAttachmentUploadTx(ctx context.Context, tx gdb.TX, tenantId string, queueId int64, storage StorageConfig, row do.SysAttachment, size int64) error {
	status, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId}).
		Fields("status").LockUpdate().Value()
	if err != nil {
		return err
	}
	if status.String() != attachmentQueueStatusProvisioning {
		return errAttachmentUploadReclaimed
	}
	if err := EnsureAttachmentQuotaAvailableTx(ctx, tx, tenantId, size); err != nil {
		return err
	}
	if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
		return err
	}
	if err := adjustAttachmentUsageTx(ctx, tx, tenantId, gconv.Int64(row.StorageConfigId), attachmentUsageDelta{files: 1, live: 1, size: size}); err != nil {
		return err
	}
	if err := MarkStorageConfigInUseTx(ctx, tx, storage); err != nil {
		return err
	}
	return pgmodel.RequireOne(dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
		Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId, Status: attachmentQueueStatusProvisioning}).
		Data(do.SysAttachmentDeleteQueue{AttachmentId: row.Id, Status: AttachmentQueueStatusDone, Error: "", ProcessedAt: gtime.Now()}).
		Update())
}

func markAttachmentCompensationPending(ctx context.Context, tenantId string, queueId int64, cause error) error {
	return WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId}).
			Data(attachmentDeleteQueueFailure(ctx, do.SysAttachmentDeleteQueue{Status: attachmentQueueStatusPending}, cause)).
			Update()
		return err
	})
}

func validateAttachmentUploadRequest(input *model.AttachmentUploadInput) error {
	if input == nil || input.File == nil {
		return inputerror.New(consts.CodeParamMissing, "upload.file_required")
	}
	return nil
}

func uploadAllowedExtensionsStrict(ctx context.Context) ([]string, error) {
	configured, err := configSvc.RuntimeStringStrict(ctx, "upload.allowedExt", ".jpg,.jpeg,.png,.gif,.webp,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip")
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(configured)
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		ext := strings.ToLower(strings.TrimSpace(part))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		result = append(result, ext)
	}
	return result, nil
}

func bytesToMegabytes(size int64) int64 {
	if size <= 0 {
		return 0
	}
	return (size + 1048575) / 1048576
}

func sanitizeUploadFilename(filename string) string {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "." || filename == string(filepath.Separator) || filename == "" {
		return "file"
	}
	return filename
}

func validateUploadSize(size, maxSizeMb int64) error {
	if maxSizeMb <= 0 || size <= maxSizeMb*1048576 {
		return nil
	}
	return inputerror.New(consts.CodeParamInvalid, "upload.too_large")
}

func validateUploadExtension(filename string, allowed []string) error {
	if len(allowed) == 0 {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(filename))
	for _, item := range allowed {
		if ext == strings.ToLower(strings.TrimSpace(item)) {
			return nil
		}
	}
	return inputerror.New(consts.CodeParamInvalid, "upload.type_not_allowed")
}

// checkPlannedUploadSize 按租户的上传大小上限检查文件；迁移已有附件沿用原文件，系统生成的文件（例如导出）
// 由各自的上限控制，都不按上传上限拒绝。
func checkPlannedUploadSize(ctx context.Context, source AttachmentUploadSource) error {
	if source.Relocating || source.GeneratedByServer {
		return nil
	}
	maxSizeMb, err := attachmentRuntimeInt64Strict(ctx, "upload.maxSizeMb", 100)
	if err != nil {
		return err
	}
	return validateUploadSize(source.Size, maxSizeMb)
}
