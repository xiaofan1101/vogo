package attachment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemcsvio "vogo/internal/service/system/csvio"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type attachmentCreatorAccessChecker func(ctx context.Context, tx gdb.TX, tableName, recordAlias string, id int64) error

type sAttachment struct {
	checkCreatorAccess attachmentCreatorAccessChecker
	uploadScanner      attachmentUploadScannerFactory
	// newObjectStore、runChunkMerge 为空时用对象存储的 SDK 客户端、在新协程里合并；测试替换成模拟存储和同步执行。
	newObjectStore func(ctx context.Context, locator AttachmentObjectLocator) (objectstore.Store, error)
	runChunkMerge  func(merge func())
}

type StoredAttachmentObject struct {
	Name     string
	Url      string
	Size     int64
	Ext      string
	MimeType string
	Driver   string
	Path     string
}

type AttachmentSignTarget struct {
	ID       int64
	Name     string
	Size     int64
	MimeType string
	Driver   string
	Locator  AttachmentObjectLocator
	Expires  int64
	// Disposition 只有 inline 时预览安全类型，空值和其他值都按下载处理（见 attachmentResponse）。
	Disposition string
}

type attachmentReadStream struct {
	Name     string
	Size     int64
	MimeType string
	Reader   io.ReadCloser
}

type AttachmentStorageDriver interface {
	Plan(ctx context.Context, tenantId string, attachmentId int64, source AttachmentUploadSource) (*StoredAttachmentObject, AttachmentObjectLocator, error)
	Save(ctx context.Context, object *StoredAttachmentObject, locator AttachmentObjectLocator, source AttachmentUploadSource) error
}

type AttachmentUploadSource struct {
	Name              string
	Size              int64
	MimeType          string
	GeneratedByServer bool
	// Relocating 表示把已有附件复制到另一个存储，沿用原文件，不再按当前上传上限检查。
	Relocating bool
	// multipart 表示大文件分片上传：对象由存储按分片拼成，不受一次 PUT 的上限限制。
	multipart bool
	Open      func() (io.ReadCloser, error)
}

func multipartAttachmentUploadSource(input *model.AttachmentUploadInput) AttachmentUploadSource {
	return multipartFileUploadSource(input.File)
}

func multipartFileUploadSource(file *multipart.FileHeader) AttachmentUploadSource {
	return AttachmentUploadSource{
		Name: file.Filename, Size: file.Size, MimeType: file.Header.Get("Content-Type"),
		Open: func() (io.ReadCloser, error) {
			opened, err := file.Open()
			if err != nil {
				return nil, err
			}
			return opened, nil
		},
	}
}

// 各存储驱动按一套平台存储配置读写对象。
type localAttachmentStorage struct {
	config StorageConfig
}
type objectAttachmentStorage struct {
	config StorageConfig
}

var attachmentTenantSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var attachmentService = &sAttachment{checkCreatorAccess: systemaccess.CheckCreatorDataScopeAccessTx, uploadScanner: configuredUploadScanner}

func Attachment() *sAttachment {
	return attachmentService
}

// 字段守卫比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess），由拥有资源的包登记。
func init() {
	fieldpolicy.RegisterRecordAccess("system:attachment", fieldpolicy.Int64RecordAccess(func(ctx context.Context, tx gdb.TX, id int64) error {
		return Attachment().authorizeAttachmentTx(ctx, tx, bizctx.TenantID(ctx), id)
	}))
}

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
func (s *sAttachment) ProcessDeleteQueue(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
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

func (s *sAttachment) ClaimAttachmentDeleteQueueItem(ctx context.Context, tenantId string) (item attachmentDeleteQueueItem, found bool, claimed bool, err error) {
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

func (s *sAttachment) finishAttachmentDeleteQueueItem(ctx context.Context, tenantId string, queueId int64, leaseAt *gtime.Time, deleteErr error) error {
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

// Usage 统计当前租户未删除的附件数量、占用空间和套餐存储配额；占用空间含回收站里的文件，与配额计算一致。
func (s *sAttachment) Usage(ctx context.Context) (*model.AttachmentUsageOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var usage struct {
		FileCount int64 `json:"file_count"`
		TotalSize int64 `json:"total_size"`
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
			Fields("COUNT(*) FILTER (WHERE deleted_at IS NULL) AS file_count, COALESCE(SUM(size), 0) AS total_size").
			Where(do.SysAttachment{TenantId: tenantId}).
			Scan(&usage)
	}); err != nil {
		return nil, err
	}
	quota, err := tenantruntime.Service().QuotaLimit(ctx, tenantId, "max_storage")
	if err != nil {
		return nil, err
	}
	maxSizeMb, err := attachmentRuntimeInt64Strict(ctx, "upload.maxSizeMb", 100)
	if err != nil {
		return nil, err
	}
	allowedExt, err := uploadAllowedExtensionsStrict(ctx)
	if err != nil {
		return nil, err
	}
	return &model.AttachmentUsageOutput{
		FileCount: usage.FileCount, TotalSize: usage.TotalSize, QuotaMb: quota,
		MaxSizeMb: maxSizeMb, AllowedExt: allowedExt,
	}, nil
}

// List 获取附件分页列表；后缀筛选不区分大小写、可带点，图片附带短期预览链接。
// 列表在短事务内读出，预览签名可能访问云凭据服务，放在事务结束后进行。
func (s *sAttachment) List(ctx context.Context, input *model.AttachmentListInput) (*model.AttachmentListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantID(ctx)
	var (
		result      []model.AttachmentItem
		total       int
		totalCapped bool
	)
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequired, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, total, totalCapped, err = s.listAttachmentsTx(ctx, tx, tenantId, input)
		return err
	}); err != nil {
		return nil, err
	}
	imageIds := make([]int64, 0, len(result))
	for _, item := range result {
		if strings.HasPrefix(item.MimeType, "image/") && isAttachmentPreviewType(item.MimeType) {
			imageIds = append(imageIds, item.Id)
		}
	}
	previews := s.signAttachmentPreviews(ctx, tenantId, imageIds)
	for index := range result {
		result[index].ThumbnailUrl = previews[result[index].Id]
	}

	return &model.AttachmentListOutput{Items: result, Total: total, TotalCapped: totalCapped}, nil
}

func (s *sAttachment) listAttachmentsTx(ctx context.Context, tx gdb.TX, tenantId string, input *model.AttachmentListInput) ([]model.AttachmentItem, int, bool, error) {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, 0, false, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, 0, false, err
	}
	// 存储配置是平台的部署信息，只在平台租户显示文件所在的配置。
	platform := tenantId == consts.DefaultTenantId

	buildModel := func() *gdb.Model {
		model := dao.SysAttachment.Ctx(ctx).TX(tx).
			As("a").
			LeftJoin("admin_user creator", attachmentCreatorJoin).
			Where("a.tenant_id", tenantId).
			Where(systemGeneratedAttachmentExcludedSQL, SystemAttachmentDeleterID)
		if input.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "a.name ILIKE ?"), pgmodel.LikeContains(input.Name))
		}
		if ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(input.Ext), ".")); ext != "" {
			model = model.Where("a.ext", ext)
		}
		if input.Driver != "" {
			model = model.Where("a.driver", input.Driver)
		}
		if uploader := strings.TrimSpace(input.Uploader); uploader != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(creator.username ILIKE ? OR creator.real_name ILIKE ?)"), pgmodel.LikeContains(uploader), pgmodel.LikeContains(uploader))
		}
		model = createdRange.Apply(model, "a.created_at")
		if platform {
			model = model.LeftJoin("public.sys_storage_config storage", "storage.id = a.storage_config_id")
		}
		return systemaccess.ApplyDataScopeModelCondition(model, attachmentCreatorScope, dataScope)
	}

	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, 0, false, err
	}

	offset := (input.Page - 1) * input.PageSize
	var result []model.AttachmentItem
	if err := buildModel().
		Fields("a.id, a.name, a.size, a.ext, a.mime_type, a.driver, a.status, a.created_by, a.created_at, COALESCE(NULLIF(creator.real_name, ''), creator.username, '') AS created_by_name, "+
			map[bool]string{true: "COALESCE(storage.name, '')", false: "''"}[platform]+" AS storage_config_name").
		Order("a.created_at DESC, a.id DESC").
		Limit(offset, input.PageSize).
		Scan(&result); err != nil {
		return nil, 0, false, err
	}
	if result == nil {
		result = []model.AttachmentItem{}
	}
	return result, total, totalCapped, nil
}

// signAttachmentPreviews 为列表中的图片生成预览链接；签名失败只影响缩略图，不影响列表。
func (s *sAttachment) signAttachmentPreviews(ctx context.Context, tenantId string, ids []int64) map[int64]string {
	if len(ids) == 0 {
		return nil
	}
	var targets []AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		targets, err = s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, ids)
		return err
	}); err != nil {
		g.Log().Warningf(ctx, "读取附件预览信息失败 error=%s", safelog.DiagnosticError(err))
		return nil
	}
	for index := range targets {
		targets[index].Disposition = attachmentDispositionInline
	}
	outputs, err := signAttachmentSignTargets(ctx, tenantId, targets, ResolveStorageCredentials)
	if err != nil {
		g.Log().Warningf(ctx, "生成附件预览链接失败 error=%s", safelog.DiagnosticError(err))
	}
	previews := make(map[int64]string, len(outputs))
	for id, output := range outputs {
		previews[id] = output.URL
	}
	return previews
}

// Delete 删除附件
func (s *sAttachment) Delete(ctx context.Context, ids []int64) error {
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
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return softDeleteAttachmentsRetainingObjectsTx(ctx, tx, ids)
	})
}

// DeleteGeneratedForTenant 幂等删除系统生成附件，供已完成租户校验的内部任务清理使用。
func (s *sAttachment) DeleteGeneratedForTenant(ctx context.Context, tenantId string, ids []int64) error {
	if strings.TrimSpace(tenantId) == "" {
		return inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return DeleteAttachmentsTx(ctx, tx, tenantId, SystemAttachmentDeleterID, ids)
	})
}

// SoftDeleteUnreferencedForTenant 软删除一个不再被任何记录引用的附件（会员注销后清理头像使用）：进回收站，文件保留，
// 管理员可以恢复或永久删除。deleted_by 留空：这是系统代会员删除的，不记在某个管理员名下；也不能记为 0，0 表示系统生成的文件，不进回收站。
// 仍有记录引用（其他会员头像、图库、合同、发票等）或附件已不存在时返回错误、不删除。
func (s *sAttachment) SoftDeleteUnreferencedForTenant(ctx context.Context, tenantId string, id int64) error {
	if strings.TrimSpace(tenantId) == "" {
		return inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantId})
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", id); err != nil {
			return err
		}
		if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
			return err
		}
		return pgmodel.RequireOne(dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).Delete())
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
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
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
		if queueItem.Id > 0 {
			if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentDeleteQueue{Id: queueItem.Id, TenantId: tenantId, AttachmentId: item.Id}).
				Data(queueData).
				Update(); err != nil {
				return err
			}
		} else if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
			Id:             snowflake.GenID(),
			TenantId:       item.TenantId,
			AttachmentId:   item.Id,
			Driver:         locator.Driver,
			Path:           locator.Path,
			Url:            locatorSnapshot,
			Status:         attachmentQueueStatusPending,
			PurgeRequested: true,
			QueuedAt:       gtime.Now(),
		}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

// Upload 上传附件（保存元数据）
func (s *sAttachment) Upload(ctx context.Context, input *model.AttachmentUploadInput) (int64, error) {
	if err := validateAttachmentUploadRequest(input); err != nil {
		return 0, err
	}
	return s.storeAttachmentSource(ctx, multipartAttachmentUploadSource(input))
}

// StoreGeneratedCSV 将服务端生成的 CSV 保存到统一附件存储，避免把大文件写进业务表。
func (s *sAttachment) StoreGeneratedCSV(ctx context.Context, download *systemcsvio.CSVDownload, size int64, fileName string) (int64, error) {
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

func (s *sAttachment) storeAttachmentSource(ctx context.Context, source AttachmentUploadSource) (int64, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	if strings.TrimSpace(tenantId) == "" || source.Open == nil || source.Size < 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "attachment.storage_params_invalid")
	}
	if err := tenantruntime.Service().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(source.Size)); err != nil {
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
	if err := tenantruntime.Service().NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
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

// SignUrl 生成文件管理页使用的临时链接；disposition 为 inline 时预览安全类型，空值、未知值都按下载处理并保留原文件名。
func (s *sAttachment) SignUrl(ctx context.Context, id int64, disposition string) (*model.AttachmentSignURLOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	if tenantId == "" {
		return nil, inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	var target AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadAuthorizedAttachmentSignTargetTx(ctx, tx, tenantId, id)
		return err
	}); err != nil {
		return nil, err
	}
	target.Disposition = normalizeAttachmentDisposition(disposition)
	return s.signAttachmentSignTarget(ctx, tenantId, target)
}

// SignUrlForTenant 获取指定租户附件的临时访问地址，供已完成租户校验的内部服务使用。
func (s *sAttachment) SignUrlForTenant(ctx context.Context, tenantId string, id int64) (*model.AttachmentSignURLOutput, error) {
	if strings.TrimSpace(tenantId) == "" {
		return nil, inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	var target AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadAttachmentSignTargetTx(ctx, tx, tenantId, id)
		return err
	}); err != nil {
		return nil, err
	}
	return s.signAttachmentSignTarget(ctx, tenantId, target)
}

// OpenForTenant 打开指定租户附件内容，供已完成业务授权校验的内部下载接口流式返回。
func (s *sAttachment) OpenForTenant(ctx context.Context, tenantId string, id int64) (*attachmentReadStream, error) {
	if strings.TrimSpace(tenantId) == "" || id <= 0 {
		return nil, inputerror.New(consts.CodeParamInvalid, "attachment.params_invalid")
	}
	var target AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadAttachmentSignTargetTx(ctx, tx, tenantId, id)
		return err
	}); err != nil {
		return nil, err
	}
	return s.OpenAttachmentTarget(ctx, tenantId, target)
}

// OpenAttachmentTarget 打开已加载并完成授权的附件对象；调用方负责关闭返回的流。
func (s *sAttachment) OpenAttachmentTarget(ctx context.Context, tenantId string, target AttachmentSignTarget) (*attachmentReadStream, error) {
	if strings.EqualFold(target.Driver, "local") {
		path, err := ResolveLocalAttachmentDownloadPath(target.Locator.Path, target.Locator.LocalRoot, tenantId)
		if err != nil {
			return nil, attachmentDownloadDeniedError()
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() != target.Size {
			_ = file.Close()
			if err != nil {
				return nil, err
			}
			return nil, gerror.New("附件文件状态异常")
		}
		return &attachmentReadStream{Name: target.Name, Size: target.Size, MimeType: target.MimeType, Reader: file}, nil
	}
	if err := validateAttachmentObjectLocator(target.Locator); err != nil {
		return nil, err
	}
	store, err := s.objectStore(ctx, target.Locator)
	if err != nil {
		return nil, err
	}
	body, size, err := store.Get(ctx, target.Locator.Path)
	if err != nil {
		return nil, ObjectStorageError("storage.object_read_rejected", err)
	}
	if size >= 0 && size != target.Size {
		_ = body.Close()
		return nil, gerror.New("附件文件大小与元数据不一致")
	}
	return &attachmentReadStream{Name: target.Name, Size: target.Size, MimeType: target.MimeType, Reader: body}, nil
}

// SignURLsForTenant 批量生成指定租户附件的临时访问地址。
// 附件与 locator 在同一个短事务内加载，云凭据在事务提交后按驱动解析一次。
func (s *sAttachment) SignURLsForTenant(ctx context.Context, tenantId string, ids []int64) (map[int64]*model.AttachmentSignURLOutput, error) {
	if strings.TrimSpace(tenantId) == "" {
		return nil, inputerror.New(consts.CodeParamMissing, "attachment.tenant_context_required")
	}
	ids = positiveUniqueAttachmentIDs(ids)
	if len(ids) == 0 {
		return map[int64]*model.AttachmentSignURLOutput{}, nil
	}
	var targets []AttachmentSignTarget
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		targets, err = s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, ids)
		return err
	}); err != nil {
		return nil, err
	}
	return signAttachmentSignTargets(ctx, tenantId, targets, ResolveStorageCredentials)
}

func (s *sAttachment) loadAuthorizedAttachmentSignTargetTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (AttachmentSignTarget, error) {
	if err := s.authorizeAttachmentTx(ctx, tx, tenantId, id); err != nil {
		return AttachmentSignTarget{}, err
	}
	return s.loadAttachmentSignTargetTx(ctx, tx, tenantId, id)
}

// authorizeAttachmentTx 文件管理只能操作数据范围内上传人的文件；系统生成的导出文件从登记起就只能在导出任务里下载。
func (s *sAttachment) authorizeAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) error {
	checkCreatorAccess := s.checkCreatorAccess
	if checkCreatorAccess == nil {
		checkCreatorAccess = systemaccess.CheckCreatorDataScopeAccessTx
	}
	if err := checkCreatorAccess(ctx, tx, "sys_attachment", "a", id); err != nil {
		return err
	}
	if tx == nil {
		return nil
	}
	return denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id)
}

func (s *sAttachment) loadAttachmentSignTargetTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (AttachmentSignTarget, error) {
	targets, err := s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, []int64{id})
	if err != nil {
		return AttachmentSignTarget{}, err
	}
	if len(targets) == 0 {
		return AttachmentSignTarget{}, inputerror.New(consts.CodeParamInvalid, "attachment.not_found")
	}
	return targets[0], nil
}

func (s *sAttachment) loadAttachmentSignTargetsTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64) ([]AttachmentSignTarget, error) {
	var attachments []struct {
		Id       int64  `json:"id"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		MimeType string `json:"mime_type"`
		Driver   string `json:"driver"`
		Path     string `json:"path"`
	}
	if err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Fields("id, name, size, mime_type, driver, path").
		Where(do.SysAttachment{TenantId: tenantId}).
		WhereIn("id", ids).
		Scan(&attachments); err != nil {
		return nil, err
	}
	if len(attachments) == 0 {
		return []AttachmentSignTarget{}, nil
	}
	locatorByAttachment, err := AttachmentLocatorSnapshotsTx(ctx, tx, tenantId, ids)
	if err != nil {
		return nil, err
	}
	expires, err := attachmentConfigInt64Tx(ctx, tx, tenantId, "upload.signUrlExpireSeconds", 300)
	if err != nil {
		return nil, err
	}
	targets := make([]AttachmentSignTarget, 0, len(attachments))
	for _, attachment := range attachments {
		locator, err := AttachmentLocatorFromSnapshot(locatorByAttachment[attachment.Id], attachment.Driver, attachment.Path)
		if err != nil {
			return nil, err
		}
		targets = append(targets, AttachmentSignTarget{
			ID: attachment.Id, Name: attachment.Name, Size: attachment.Size, MimeType: attachment.MimeType,
			Driver: attachment.Driver, Locator: locator, Expires: expires,
		})
	}
	return targets, nil
}

// AttachmentLocatorSnapshotsTx 返回每个附件最新登记的存储定位快照。
func AttachmentLocatorSnapshotsTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64) (map[int64]string, error) {
	var queueItems []struct {
		AttachmentId int64  `json:"attachment_id"`
		Url          string `json:"url"`
	}
	if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
		Fields("attachment_id, url").
		Where(do.SysAttachmentDeleteQueue{TenantId: tenantId}).
		WhereIn("attachment_id", ids).
		Order("attachment_id ASC, created_at DESC").
		Scan(&queueItems); err != nil {
		return nil, err
	}
	locatorByAttachment := make(map[int64]string, len(queueItems))
	for _, queueItem := range queueItems {
		if _, exists := locatorByAttachment[queueItem.AttachmentId]; !exists {
			locatorByAttachment[queueItem.AttachmentId] = queueItem.Url
		}
	}
	return locatorByAttachment, nil
}

func (s *sAttachment) signAttachmentSignTarget(ctx context.Context, tenantId string, target AttachmentSignTarget) (*model.AttachmentSignURLOutput, error) {
	outputs, err := signAttachmentSignTargets(ctx, tenantId, []AttachmentSignTarget{target}, ResolveStorageCredentials)
	if output := outputs[target.ID]; output != nil {
		return output, err
	}
	return nil, err
}

// presignAttachmentTarget 按附件上传时的存储位置生成限时地址，要求存储按附件的下载方式和内容类型响应。
func presignAttachmentTarget(ctx context.Context, target AttachmentSignTarget, creds storageCredentials, expires int64) (string, error) {
	if err := validateAttachmentObjectLocator(target.Locator); err != nil {
		return "", err
	}
	store, err := openLocatorObjectStoreWith(ctx, target.Locator, creds)
	if err != nil {
		return "", err
	}
	disposition, contentType := attachmentResponse(target)
	return PresignObjectDownload(ctx, store, target.Locator.Path, expires, objectstore.PresignOptions{ContentDisposition: disposition, ContentType: contentType})
}

// objectStore 按附件定位快照建立对象存储客户端；测试替换成模拟存储。
func (s *sAttachment) objectStore(ctx context.Context, locator AttachmentObjectLocator) (objectstore.Store, error) {
	if s.newObjectStore != nil {
		return s.newObjectStore(ctx, locator)
	}
	return openLocatorObjectStore(ctx, locator)
}

// attachmentCredentialResolver 按附件定位快照记录的存储配置取凭据。
type attachmentCredentialResolver func(context.Context, AttachmentObjectLocator) (storageCredentials, error)

type attachmentCredentialResolution struct {
	Credentials storageCredentials
	Err         error
}

func signAttachmentSignTargets(ctx context.Context, tenantId string, targets []AttachmentSignTarget, resolveCredentials attachmentCredentialResolver) (map[int64]*model.AttachmentSignURLOutput, error) {
	outputs := make(map[int64]*model.AttachmentSignURLOutput, len(targets))
	credentialByRef := make(map[string]attachmentCredentialResolution)
	now := time.Now().UTC()
	var firstErr error
	for _, target := range targets {
		driver := strings.ToLower(strings.TrimSpace(target.Driver))
		expires := normalizeAttachmentSignExpires(target.Expires)
		expiresAt := now.Add(time.Duration(expires) * time.Second).Unix()
		var signedURL string
		var err error
		switch {
		case driver == "local":
			signedURL, err = buildLocalAttachmentDownloadURL(ctx, tenantId, target.ID, expiresAt, target.Disposition)
		case objectstore.IsDriver(driver):
			resolution, exists := credentialByRef[target.Locator.CredentialRef]
			if !exists {
				resolution.Credentials, resolution.Err = resolveCredentials(ctx, target.Locator)
				credentialByRef[target.Locator.CredentialRef] = resolution
			}
			if resolution.Err != nil {
				err = resolution.Err
			} else {
				signedURL, err = presignAttachmentTarget(ctx, target, resolution.Credentials, expires)
			}
		default:
			err = inputerror.New(consts.CodeParamInvalid, "storage.driver_unknown")
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		outputs[target.ID] = &model.AttachmentSignURLOutput{URL: signedURL, ExpiresAt: expiresAt}
	}
	return outputs, firstErr
}

func positiveUniqueAttachmentIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

// AttachmentDriverFor 返回按该存储配置读写对象的驱动。
func AttachmentDriverFor(config StorageConfig) (AttachmentStorageDriver, error) {
	switch {
	case config.Driver == "local":
		return localAttachmentStorage{config: config}, nil
	case objectstore.IsDriver(config.Driver):
		return objectAttachmentStorage{config: config}, nil
	default:
		return nil, inputerror.New(consts.CodeParamInvalid, "storage.driver_unknown")
	}
}

func attachmentConfigStringTx(ctx context.Context, tx gdb.TX, tenantId, key, fallback string) (string, error) {
	if value, ok, err := systemconfig.Config().RuntimeValueForTenantTx(ctx, tx, tenantId, key); err != nil {
		return "", err
	} else if ok {
		return value, nil
	}
	return fallback, nil
}

func attachmentConfigInt64Tx(ctx context.Context, tx gdb.TX, tenantId, key string, fallback int64) (int64, error) {
	value, err := attachmentConfigStringTx(ctx, tx, tenantId, key, strconv.FormatInt(fallback, 10))
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return fallback, nil
	}
	return parsed, nil
}

func attachmentRuntimeInt64Strict(ctx context.Context, key string, fallback int64) (int64, error) {
	value, err := systemconfig.Config().RuntimeStringStrict(ctx, key, strconv.FormatInt(fallback, 10))
	if err != nil {
		return 0, err
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return fallback, nil
	}
	return parsed, nil
}

func (s localAttachmentStorage) Plan(ctx context.Context, tenantId string, attachmentId int64, source AttachmentUploadSource) (*StoredAttachmentObject, AttachmentObjectLocator, error) {
	if err := validateAttachmentTenantSegment(tenantId); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	if err := checkPlannedUploadSize(ctx, source); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}

	originalName := sanitizeUploadFilename(source.Name)
	if !source.GeneratedByServer {
		allowedExtensions, err := uploadAllowedExtensionsStrict(ctx)
		if err != nil {
			return nil, AttachmentObjectLocator{}, err
		}
		if err := validateUploadExtension(originalName, allowedExtensions); err != nil {
			return nil, AttachmentObjectLocator{}, err
		}
	}

	canonicalRoot, err := CanonicalAttachmentPath(s.config.LocalPath)
	if err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	if filepath.Dir(canonicalRoot) == canonicalRoot {
		return nil, AttachmentObjectLocator{}, inputerror.New(consts.CodeParamInvalid, "storage.local_root_forbidden")
	}
	dateDir := time.Now().Format("20060102")
	dstDir := gfile.Join(canonicalRoot, tenantId, dateDir)
	extWithDot := strings.ToLower(filepath.Ext(originalName))
	savedName := fmt.Sprintf("%d%s", attachmentId, extWithDot)

	ext := strings.TrimPrefix(extWithDot, ".")
	path := gfile.Join(dstDir, savedName)
	object := &StoredAttachmentObject{
		Name:     originalName,
		Url:      "",
		Size:     source.Size,
		Ext:      ext,
		MimeType: source.MimeType,
		Driver:   "local",
		Path:     path,
	}
	locator := AttachmentObjectLocator{
		Version:       AttachmentLocatorVersion,
		Driver:        "local",
		Path:          path,
		LocalRoot:     canonicalRoot,
		CredentialRef: StorageCredentialRef(s.config.Id),
	}
	return object, locator, nil
}

func (localAttachmentStorage) Save(_ context.Context, object *StoredAttachmentObject, _ AttachmentObjectLocator, source AttachmentUploadSource) error {
	return SaveAttachmentSource(source, object.Path)
}

func saveMultipartFile(file *multipart.FileHeader, destinationPath string) (err error) {
	return SaveAttachmentSource(multipartFileUploadSource(file), destinationPath)
}

func SaveAttachmentSource(source AttachmentUploadSource, destinationPath string) (err error) {
	if err = os.MkdirAll(filepath.Dir(destinationPath), 0o750); err != nil {
		return inputerror.Wrap(err, "attachment.local_dir_create_failed")
	}
	reader, err := source.Open()
	if err != nil {
		return inputerror.Wrap(err, "attachment.upload_open_failed")
	}
	defer reader.Close()

	// 新上传的附件独占创建，不覆盖已有文件。迁移复制的是同一个附件，中断或往返迁移会在同一路径留下
	// 上次的文件，先写同目录的临时文件再替换，否则每次重试都失败直到迁移停止。
	writePath := destinationPath
	var destination *os.File
	if source.Relocating {
		destination, err = os.CreateTemp(filepath.Dir(destinationPath), filepath.Base(destinationPath)+".*.part")
		if err == nil {
			writePath = destination.Name()
			err = destination.Chmod(0o640)
		}
	} else {
		destination, err = os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	}
	if err != nil {
		if destination != nil {
			_ = destination.Close()
			_ = os.Remove(writePath)
		}
		return inputerror.Wrap(err, "attachment.local_create_failed")
	}
	completed := false
	defer func() {
		if !completed {
			_ = destination.Close()
			_ = os.Remove(writePath)
		}
	}()
	written, err := io.Copy(destination, io.LimitReader(reader, source.Size+1))
	if err != nil {
		return inputerror.Wrap(err, "attachment.local_save_failed")
	}
	if written != source.Size {
		return inputerror.New(consts.CodeParamInvalid, "upload.size_mismatch")
	}
	if err = destination.Close(); err != nil {
		return inputerror.Wrap(err, "attachment.local_close_failed")
	}
	if writePath != destinationPath {
		if err = os.Rename(writePath, destinationPath); err != nil {
			return inputerror.Wrap(err, "attachment.local_save_failed")
		}
	}
	completed = true
	return nil
}

// remoteAttachmentObjectURL 返回对象存储附件登记的地址：配置了公开访问域名时是公开地址，否则是对象键。
// 只用于记录，读写对象都按定位快照经 SDK 访问。
func remoteAttachmentObjectURL(config StorageConfig, key string) string {
	return ObjectStoragePublicURL(config.PublicBaseUrl, key)
}

// Plan 按当前配置检查大小上限和后缀，定下对象键和定位快照（上传时的存储位置，之后下载、删除都按它）。
func (s objectAttachmentStorage) Plan(ctx context.Context, tenantId string, attachmentId int64, source AttachmentUploadSource) (*StoredAttachmentObject, AttachmentObjectLocator, error) {
	object, err := planRemoteUploadObject(ctx, tenantId, attachmentId, source, s.config.Driver)
	if err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	if s.config.Endpoint == "" || s.config.Bucket == "" {
		return nil, AttachmentObjectLocator{}, inputerror.New(consts.CodeParamMissing, "storage.object_config_incomplete")
	}
	if _, err := CredentialsForStorage(s.config); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	object.Url = remoteAttachmentObjectURL(s.config, object.Path)
	locator := AttachmentObjectLocator{
		Version:       AttachmentLocatorVersion,
		Driver:        s.config.Driver,
		Path:          object.Path,
		Endpoint:      s.config.Endpoint,
		Bucket:        s.config.Bucket,
		Region:        s.config.Region,
		CredentialRef: StorageCredentialRef(s.config.Id),
	}
	return object, locator, nil
}

// Save 先把文件写到临时文件（核对大小，SDK 签名或重试时可以从头再读），再一次写入对象存储。
// 对象登记的类型只对可预览的安全类型保留原类型，其余一律存为 application/octet-stream：桶公开读或有人直接访问对象地址时，
// 也不会被浏览器当网页打开。
func (s objectAttachmentStorage) Save(ctx context.Context, object *StoredAttachmentObject, locator AttachmentObjectLocator, source AttachmentUploadSource) error {
	store, err := openLocatorObjectStoreWith(ctx, locator, storageCredentials{AccessKey: s.config.AccessKey, SecretKey: s.config.SecretKey})
	if err != nil {
		return err
	}
	staged, cleanup, err := stageAttachmentUpload(source)
	if err != nil {
		return err
	}
	defer cleanup()
	err = store.Put(ctx, locator.Path, staged, object.Size, attachmentServedContentType(object.MimeType))
	return ObjectStorageError("storage.object_upload_rejected", err)
}

// objectExceedsSinglePut 是对象超过这种存储一次 PUT 能写入的上限时的报错（单位 GB）。
func objectExceedsSinglePut(driver string) error {
	return inputerror.New(consts.CodeParamInvalid, objectTooLargeKey, i18n.Params{"max": objectstore.MaxSinglePut(driver) >> 30})
}

const objectTooLargeKey = "storage.object_too_large"

// IsObjectExceedsSinglePut 判断报错是不是对象超过一次 PUT 的上限（重试也不会成功）。
func IsObjectExceedsSinglePut(err error) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == objectTooLargeKey
}

func planRemoteUploadObject(ctx context.Context, tenantId string, attachmentId int64, source AttachmentUploadSource, driver string) (*StoredAttachmentObject, error) {
	if err := validateAttachmentTenantSegment(tenantId); err != nil {
		return nil, err
	}
	// 分片上传不受一次 PUT 的上限限制，由分片数上限约束。
	if !source.multipart && source.Size > objectstore.MaxSinglePut(driver) {
		return nil, objectExceedsSinglePut(driver)
	}
	if err := checkPlannedUploadSize(ctx, source); err != nil {
		return nil, err
	}
	originalName := sanitizeUploadFilename(source.Name)
	if !source.GeneratedByServer {
		allowedExtensions, err := uploadAllowedExtensionsStrict(ctx)
		if err != nil {
			return nil, err
		}
		if err := validateUploadExtension(originalName, allowedExtensions); err != nil {
			return nil, err
		}
	}
	extWithDot := strings.ToLower(filepath.Ext(originalName))
	ext := strings.TrimPrefix(extWithDot, ".")
	dateDir := time.Now().Format("20060102")
	savedName := fmt.Sprintf("%d%s", attachmentId, extWithDot)
	key := fmt.Sprintf("%s/%s/%s", tenantId, dateDir, savedName)
	return &StoredAttachmentObject{
		Name:     originalName,
		Size:     source.Size,
		Ext:      ext,
		MimeType: source.MimeType,
		Driver:   driver,
		Path:     key,
	}, nil
}

func stageMultipartUpload(file *multipart.FileHeader) (*os.File, func(), error) {
	return stageAttachmentUpload(multipartFileUploadSource(file))
}

// stageAttachmentUpload 把上传的文件写到权限 0600 的临时文件并核对大小，返回定位到开头的文件和清理函数。
func stageAttachmentUpload(source AttachmentUploadSource) (*os.File, func(), error) {
	openedFile, err := source.Open()
	if err != nil {
		return nil, nil, err
	}
	defer openedFile.Close()

	staged, err := os.CreateTemp("", "vogo-attachment-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = staged.Close()
		_ = os.Remove(staged.Name())
	}
	written, err := io.CopyBuffer(staged, io.LimitReader(openedFile, source.Size+1), make([]byte, 32*1024))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if written != source.Size {
		cleanup()
		return nil, nil, inputerror.New(consts.CodeParamInvalid, "upload.size_mismatch")
	}
	if _, err := staged.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, err
	}
	return staged, cleanup, nil
}

func validateAttachmentTenantSegment(tenantId string) error {
	tenantId = strings.TrimSpace(tenantId)
	if tenantId == "" || tenantId == "." || tenantId == ".." || filepath.IsAbs(tenantId) || !attachmentTenantSegmentPattern.MatchString(tenantId) {
		return inputerror.New(consts.CodeParamInvalid, "attachment.tenant_path_invalid")
	}
	return nil
}

func ObjectStoragePublicURL(baseURL, key string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if baseURL == "" {
		return key
	}
	return baseURL + "/" + key
}

func normalizeAttachmentSignExpires(expires int64) int64 {
	if expires <= 0 {
		return 300
	}
	if expires > 3600 {
		return 3600
	}
	return expires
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

// CanonicalAttachmentPath resolves symlinks in the deepest existing ancestor,
// so a missing target below a symlinked directory is still checked against the
// real upload root before deletion.
func CanonicalAttachmentPath(path string) (string, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return "", inputerror.New(consts.CodeParamInvalid, "attachment.local_path_required")
	}
	// 本地存储的路径相对数据目录的 upload/（见 datadir），不随服务的运行目录变化。
	if !filepath.IsAbs(trimmedPath) {
		trimmedPath = filepath.Join(datadir.Path(datadir.Upload), trimmedPath)
	}
	absolutePath, err := filepath.Abs(filepath.Clean(trimmedPath))
	if err != nil {
		return "", err
	}
	currentPath := absolutePath
	missingParts := make([]string, 0, 4)
	for {
		resolvedPath, resolveErr := filepath.EvalSymlinks(currentPath)
		if resolveErr == nil {
			for index := len(missingParts) - 1; index >= 0; index-- {
				resolvedPath = filepath.Join(resolvedPath, missingParts[index])
			}
			return filepath.Clean(resolvedPath), nil
		}
		if !os.IsNotExist(resolveErr) {
			return "", resolveErr
		}
		parentPath := filepath.Dir(currentPath)
		if parentPath == currentPath {
			return absolutePath, nil
		}
		missingParts = append(missingParts, filepath.Base(currentPath))
		currentPath = parentPath
	}
}

func uploadAllowedExtensionsStrict(ctx context.Context) ([]string, error) {
	configured, err := systemconfig.Config().RuntimeStringStrict(ctx, "upload.allowedExt", ".jpg,.jpeg,.png,.gif,.webp,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip")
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
