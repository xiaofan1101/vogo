package system

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/inputerror"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type attachmentCreatorAccessChecker func(ctx context.Context, tx gdb.TX, tableName, recordAlias string, id int64) error

type sAttachment struct {
	checkCreatorAccess attachmentCreatorAccessChecker
}

type storedAttachmentObject struct {
	Name     string
	Url      string
	Size     int64
	Ext      string
	MimeType string
	Driver   string
	Path     string
}

type attachmentSignTarget struct {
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

type attachmentStorageDriver interface {
	Plan(ctx context.Context, tenantId string, attachmentId int64, source attachmentUploadSource) (*storedAttachmentObject, AttachmentObjectLocator, error)
	Save(ctx context.Context, object *storedAttachmentObject, locator AttachmentObjectLocator, source attachmentUploadSource) error
}

type attachmentUploadSource struct {
	name              string
	size              int64
	mimeType          string
	generatedByServer bool
	// relocating 表示把已有附件复制到另一个存储，沿用原文件，不再按当前上传上限检查。
	relocating bool
	open       func() (io.ReadCloser, error)
}

func multipartAttachmentUploadSource(input *model.AttachmentUploadInput) attachmentUploadSource {
	return multipartFileUploadSource(input.File)
}

func multipartFileUploadSource(file *multipart.FileHeader) attachmentUploadSource {
	return attachmentUploadSource{
		name: file.Filename, size: file.Size, mimeType: file.Header.Get("Content-Type"),
		open: func() (io.ReadCloser, error) {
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
	config storageConfig
}
type s3AttachmentStorage struct {
	config storageConfig
}
type ossAttachmentStorage struct {
	config storageConfig
}

type s3Credentials struct {
	AccessKey    string
	SecretKey    string
	SessionToken string
}

type awsCredentialResponse struct {
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
}

var attachmentTenantSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var attachmentService = &sAttachment{checkCreatorAccess: CheckCreatorDataScopeAccessTx}

func Attachment() *sAttachment {
	return attachmentService
}

type attachmentDeleteQueueItem struct {
	Id           int64  `json:"id"`
	AttachmentId int64  `json:"attachment_id"`
	Driver       string `json:"driver"`
	Path         string `json:"path"`
	Url          string `json:"url"`
	Status       string `json:"status"`
	Locator      AttachmentObjectLocator
	LeaseAt      *gtime.Time
}

// ProcessDeleteQueue 使用短事务逐项抢占，远端 HTTP/本地文件删除在事务外执行。
func (s *sAttachment) ProcessDeleteQueue(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		for processed := 0; processed < 50; processed++ {
			item, found, claimed, err := s.claimAttachmentDeleteQueueItem(ctx, scope.Id)
			if err != nil {
				return err
			}
			if !found {
				break
			}
			if !claimed {
				continue
			}
			deleteErr := deleteAttachmentObjectByLocatorOutsideTransaction(ctx, scope.Id, item.Locator)
			if err := s.finishAttachmentDeleteQueueItem(ctx, scope.Id, item.Id, item.LeaseAt, deleteErr); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *sAttachment) claimAttachmentDeleteQueueItem(ctx context.Context, tenantId string) (item attachmentDeleteQueueItem, found bool, claimed bool, err error) {
	err = withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Fields("id, attachment_id, driver, path, url, status").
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
			Scan(&item); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if item.Id == 0 {
			return nil
		}
		found = true
		if item.Status == attachmentQueueStatusProvisioning {
			count, err := dao.SysAttachment.Ctx(ctx).TX(tx).
				Where(do.SysAttachment{Id: item.AttachmentId, TenantId: tenantId}).
				Count()
			if err != nil {
				return err
			}
			if count > 0 {
				_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
					Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId, Status: attachmentQueueStatusProvisioning}).
					Data(do.SysAttachmentDeleteQueue{Status: AttachmentQueueStatusDone, Error: "", ProcessedAt: gtime.Now()}).
					Update()
				return err
			}
		}
		locator, locatorErr := AttachmentLocatorFromSnapshot(item.Url, item.Driver, item.Path)
		if locatorErr != nil {
			_, updateErr := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId}).
				Data(do.SysAttachmentDeleteQueue{Status: "failed", Error: attachmentDeleteQueueError(ctx, locatorErr), ProcessedAt: gtime.Now()}).
				Update()
			return updateErr
		}
		locatorSnapshot, err := encodeAttachmentObjectLocator(locator)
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
	return withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		data := do.SysAttachmentDeleteQueue{ProcessedAt: gtime.Now()}
		if deleteErr == nil {
			data.Status = AttachmentQueueStatusDone
			data.Error = ""
		} else {
			data.Status = gdb.Raw("CASE WHEN retry_count >= 4 THEN 'failed' ELSE 'processing' END")
			data.RetryCount = gdb.Raw("retry_count + 1")
			data.Error = attachmentDeleteQueueError(ctx, deleteErr)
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
	tenantId := bizctx.TenantID(ctx)
	var (
		result []model.AttachmentItem
		total  int
	)
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequired, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, total, err = s.listAttachmentsTx(ctx, tx, tenantId, input)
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

	return &model.AttachmentListOutput{Items: result, Total: total}, nil
}

func (s *sAttachment) listAttachmentsTx(ctx context.Context, tx gdb.TX, tenantId string, input *model.AttachmentListInput) ([]model.AttachmentItem, int, error) {
	dataScope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, 0, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, 0, err
	}
	// 存储配置是平台的部署信息，只在平台租户显示文件所在的配置。
	platform := tenantId == consts.DefaultTenantId

	buildModel := func() *gdb.Model {
		model := dao.SysAttachment.Ctx(ctx).TX(tx).
			As("a").
			LeftJoin("admin_user creator", attachmentCreatorJoin).
			Where("a.tenant_id", tenantId).
			Where(systemGeneratedAttachmentExcludedSQL, systemAttachmentDeleterID)
		if input.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "a.name ILIKE ?"), "%"+input.Name+"%")
		}
		if ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(input.Ext), ".")); ext != "" {
			model = model.Where("a.ext", ext)
		}
		if input.Driver != "" {
			model = model.Where("a.driver", input.Driver)
		}
		if uploader := strings.TrimSpace(input.Uploader); uploader != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(creator.username ILIKE ? OR creator.real_name ILIKE ?)"), "%"+uploader+"%", "%"+uploader+"%")
		}
		model = createdRange.Apply(model, "a.created_at")
		if platform {
			model = model.LeftJoin("public.sys_storage_config storage", "storage.id = a.storage_config_id")
		}
		return ApplyDataScopeModelCondition(model, attachmentCreatorScope, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, 0, err
	}

	offset := (input.Page - 1) * input.PageSize
	var result []model.AttachmentItem
	if err := buildModel().
		Fields("a.id, a.name, a.size, a.ext, a.mime_type, a.driver, a.status, a.created_by, a.created_at, COALESCE(NULLIF(creator.real_name, ''), creator.username, '') AS created_by_name, "+
			map[bool]string{true: "COALESCE(storage.name, '')", false: "''"}[platform]+" AS storage_config_name").
		Order("a.created_at DESC, a.id DESC").
		Limit(offset, input.PageSize).
		Scan(&result); err != nil {
		return nil, 0, err
	}
	if result == nil {
		result = []model.AttachmentItem{}
	}
	return result, total, nil
}

// signAttachmentPreviews 为列表中的图片生成预览链接；签名失败只影响缩略图，不影响列表。
func (s *sAttachment) signAttachmentPreviews(ctx context.Context, tenantId string, ids []int64) map[int64]string {
	if len(ids) == 0 {
		return nil
	}
	var targets []attachmentSignTarget
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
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
	outputs, err := signAttachmentSignTargets(ctx, tenantId, targets, resolveStorageCredentials)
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
		if err := CheckCreatorDataScopeAccess(ctx, "sys_attachment", "a", id); err != nil {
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
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return deleteAttachmentsTx(ctx, tx, tenantId, systemAttachmentDeleterID, ids)
	})
}

// systemAttachmentDeleterID 标识系统生成的文件（导出文件）：登记时就记在 deleted_by 上，系统清理到期或失败的导出文件时
// 也记录它。这类文件只能由导出任务复核后下载，不出现在文件管理里，也不进回收站。
const systemAttachmentDeleterID int64 = 0

// systemGeneratedAttachmentExcludedSQL 排除系统生成文件的列表条件；普通附件未删除时 deleted_by 为空。
const systemGeneratedAttachmentExcludedSQL = "a.deleted_by IS DISTINCT FROM ?"

// denySystemGeneratedAttachmentTx 拒绝文件管理操作系统生成的文件；导出文件只能在导出任务里下载。
func denySystemGeneratedAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) error {
	count, err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Where(do.SysAttachment{TenantId: tenantId, Id: id, DeletedBy: systemAttachmentDeleterID}).Count()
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
		Where(do.SysAttachment{TenantId: tenantId, Id: attachmentId, DeletedBy: systemAttachmentDeleterID}).
		WhereNotNull("deleted_at").Count()
	return count > 0, err
}

func deleteAttachmentsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, ids []int64) error {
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
			Scan(&item); err != nil && !dbmodel.IsNoRows(err) {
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
			Scan(&queueItem); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		locator, locatorErr := AttachmentLocatorFromSnapshot(queueItem.Url, item.Driver, item.Path)
		if locatorErr != nil {
			return locatorErr
		}
		locatorSnapshot, err := encodeAttachmentObjectLocator(locator)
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
			Id:             utility.GenID(),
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
func (s *sAttachment) StoreGeneratedCSV(ctx context.Context, download *CSVDownload, size int64, fileName string) (int64, error) {
	if download == nil || size < 0 || strings.TrimSpace(fileName) == "" {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "导出文件无效")
	}
	source := attachmentUploadSource{
		name: fileName, size: size, mimeType: "text/csv; charset=utf-8", generatedByServer: true,
		open: func() (io.ReadCloser, error) {
			return os.Open(download.path)
		},
	}
	return s.storeAttachmentSource(ctx, source)
}

func (s *sAttachment) storeAttachmentSource(ctx context.Context, source attachmentUploadSource) (int64, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	if strings.TrimSpace(tenantId) == "" || source.open == nil || source.size < 0 {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储参数无效")
	}
	if err := tenantruntime.Service().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(source.size)); err != nil {
		return 0, err
	}
	if !source.generatedByServer {
		mimeType, err := sniffAttachmentSource(source)
		if err != nil {
			return 0, err
		}
		source.mimeType = mimeType
	}
	storage, err := defaultStorageConfig(ctx)
	if err != nil {
		return 0, err
	}
	driver, err := attachmentDriverFor(storage)
	if err != nil {
		return 0, err
	}
	id := utility.GenID()
	object, locator, err := driver.Plan(ctx, tenantId, id, source)
	if err != nil {
		return 0, err
	}
	locatorSnapshot, err := encodeAttachmentObjectLocator(locator)
	if err != nil {
		return 0, err
	}
	queueId := utility.GenID()
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, insertErr := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
			Id:           queueId,
			TenantId:     tenantId,
			AttachmentId: id,
			Driver:       locator.Driver,
			Path:         locator.Path,
			Url:          locatorSnapshot,
			Status:       attachmentQueueStatusProvisioning,
		}).Insert()
		return insertErr
	}); err != nil {
		return 0, err
	}
	if err := driver.Save(ctx, object, locator, source); err != nil {
		if markErr := markAttachmentCompensationPending(ctx, tenantId, queueId, err); markErr != nil {
			g.Log().Warningf(ctx, "附件上传失败后补偿队列激活失败 error=%s", safelog.DiagnosticError(markErr))
		}
		return 0, err
	}

	err = withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return finalizeAttachmentUploadTx(ctx, tx, tenantId, queueId, storage, newStoredAttachmentRow(tenantId, id, userId, storage.Id, object, source.generatedByServer), object.Size)
	})
	if err != nil {
		// 记录已被清理任务领走时对象由清理流程处理，不再重复申请补偿。
		if !errors.Is(err, errAttachmentUploadReclaimed) {
			if markErr := markAttachmentCompensationPending(ctx, tenantId, queueId, err); markErr != nil {
				g.Log().Warningf(ctx, "附件元数据写入失败后补偿队列激活失败 error=%s", safelog.DiagnosticError(markErr))
			}
		}
		return 0, err
	}
	if err := tenantruntime.Service().NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
		g.Log().Warningf(ctx, "生成存储配额通知失败 error=%s", safelog.DiagnosticError(err))
	}
	return id, nil
}

// newStoredAttachmentRow 返回登记一个已写入存储的文件所用的附件记录。系统生成的文件（导出文件）在登记时就把
// deleted_by 记为 systemAttachmentDeleterID：从这一刻起它就不属于文件管理，不依赖导出任务随后写入 attachment_id。
func newStoredAttachmentRow(tenantId string, id, userId, storageConfigId int64, object *storedAttachmentObject, generatedByServer bool) do.SysAttachment {
	var generatedMarker any
	if generatedByServer {
		generatedMarker = systemAttachmentDeleterID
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
var errAttachmentUploadReclaimed = inputerror.Invalid("上传耗时过长已被中断，请重新上传")

// finalizeAttachmentUploadTx 登记上传完成的附件，并把上传中的记录标为完成。先锁住并核对记录仍是上传中，
// 已被清理任务领走时本次上传作废，不登记指向已删除对象的附件。
func finalizeAttachmentUploadTx(ctx context.Context, tx gdb.TX, tenantId string, queueId int64, storage storageConfig, row do.SysAttachment, size int64) error {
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
	if err := markStorageConfigInUseTx(ctx, tx, storage); err != nil {
		return err
	}
	_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
		Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId, Status: attachmentQueueStatusProvisioning}).
		Data(do.SysAttachmentDeleteQueue{Status: AttachmentQueueStatusDone, Error: "", ProcessedAt: gtime.Now()}).
		Update()
	return err
}

func markAttachmentCompensationPending(ctx context.Context, tenantId string, queueId int64, cause error) error {
	return withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: queueId, TenantId: tenantId}).
			Data(do.SysAttachmentDeleteQueue{
				Status: attachmentQueueStatusPending,
				Error:  attachmentDeleteQueueError(ctx, cause),
			}).
			Update()
		return err
	})
}

func validateAttachmentUploadRequest(input *model.AttachmentUploadInput) error {
	if input == nil || input.File == nil {
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "请选择要上传的文件")
	}
	return nil
}

// SignUrl 生成文件管理页使用的临时链接；disposition 为 inline 时预览安全类型，空值、未知值都按下载处理并保留原文件名。
func (s *sAttachment) SignUrl(ctx context.Context, id int64, disposition string) (*model.AttachmentSignURLOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	if tenantId == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	var target attachmentSignTarget
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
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
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	var target attachmentSignTarget
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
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
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件参数无效")
	}
	var target attachmentSignTarget
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadAttachmentSignTargetTx(ctx, tx, tenantId, id)
		return err
	}); err != nil {
		return nil, err
	}
	return s.openAttachmentTarget(ctx, tenantId, target)
}

// openAttachmentTarget 打开已加载并完成授权的附件对象；调用方负责关闭返回的流。
func (s *sAttachment) openAttachmentTarget(ctx context.Context, tenantId string, target attachmentSignTarget) (*attachmentReadStream, error) {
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
	signed, err := s.signAttachmentSignTarget(ctx, tenantId, target)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, signed.URL, nil)
	if err != nil {
		return nil, err
	}
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 2048))
		return nil, fmt.Errorf("读取附件对象失败: %s", response.Status)
	}
	if response.ContentLength >= 0 && response.ContentLength != target.Size {
		_ = response.Body.Close()
		return nil, gerror.New("附件文件大小与元数据不一致")
	}
	return &attachmentReadStream{Name: target.Name, Size: target.Size, MimeType: target.MimeType, Reader: response.Body}, nil
}

// SignURLsForTenant 批量生成指定租户附件的临时访问地址。
// 附件与 locator 在同一个短事务内加载，云凭据在事务提交后按驱动解析一次。
func (s *sAttachment) SignURLsForTenant(ctx context.Context, tenantId string, ids []int64) (map[int64]*model.AttachmentSignURLOutput, error) {
	if strings.TrimSpace(tenantId) == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	ids = positiveUniqueAttachmentIDs(ids)
	if len(ids) == 0 {
		return map[int64]*model.AttachmentSignURLOutput{}, nil
	}
	var targets []attachmentSignTarget
	if err := withAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		targets, err = s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, ids)
		return err
	}); err != nil {
		return nil, err
	}
	return signAttachmentSignTargets(ctx, tenantId, targets, resolveStorageCredentials)
}

func (s *sAttachment) loadAuthorizedAttachmentSignTargetTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (attachmentSignTarget, error) {
	if err := s.authorizeAttachmentTx(ctx, tx, tenantId, id); err != nil {
		return attachmentSignTarget{}, err
	}
	return s.loadAttachmentSignTargetTx(ctx, tx, tenantId, id)
}

// authorizeAttachmentTx 文件管理只能操作数据范围内上传人的文件；系统生成的导出文件从登记起就只能在导出任务里下载。
func (s *sAttachment) authorizeAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) error {
	checkCreatorAccess := s.checkCreatorAccess
	if checkCreatorAccess == nil {
		checkCreatorAccess = CheckCreatorDataScopeAccessTx
	}
	if err := checkCreatorAccess(ctx, tx, "sys_attachment", "a", id); err != nil {
		return err
	}
	if tx == nil {
		return nil
	}
	return denySystemGeneratedAttachmentTx(ctx, tx, tenantId, id)
}

func (s *sAttachment) loadAttachmentSignTargetTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (attachmentSignTarget, error) {
	targets, err := s.loadAttachmentSignTargetsTx(ctx, tx, tenantId, []int64{id})
	if err != nil {
		return attachmentSignTarget{}, err
	}
	if len(targets) == 0 {
		return attachmentSignTarget{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件不存在")
	}
	return targets[0], nil
}

func (s *sAttachment) loadAttachmentSignTargetsTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64) ([]attachmentSignTarget, error) {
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
		return []attachmentSignTarget{}, nil
	}
	locatorByAttachment, err := attachmentLocatorSnapshotsTx(ctx, tx, tenantId, ids)
	if err != nil {
		return nil, err
	}
	expires, err := attachmentConfigInt64Tx(ctx, tx, tenantId, "upload.signUrlExpireSeconds", 300)
	if err != nil {
		return nil, err
	}
	targets := make([]attachmentSignTarget, 0, len(attachments))
	for _, attachment := range attachments {
		locator, err := AttachmentLocatorFromSnapshot(locatorByAttachment[attachment.Id], attachment.Driver, attachment.Path)
		if err != nil {
			return nil, err
		}
		targets = append(targets, attachmentSignTarget{
			ID: attachment.Id, Name: attachment.Name, Size: attachment.Size, MimeType: attachment.MimeType,
			Driver: attachment.Driver, Locator: locator, Expires: expires,
		})
	}
	return targets, nil
}

// attachmentLocatorSnapshotsTx 返回每个附件最新登记的存储定位快照。
func attachmentLocatorSnapshotsTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64) (map[int64]string, error) {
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

func (s *sAttachment) signAttachmentSignTarget(ctx context.Context, tenantId string, target attachmentSignTarget) (*model.AttachmentSignURLOutput, error) {
	outputs, err := signAttachmentSignTargets(ctx, tenantId, []attachmentSignTarget{target}, resolveStorageCredentials)
	if output := outputs[target.ID]; output != nil {
		return output, err
	}
	return nil, err
}

// attachmentCredentialResolver 按附件定位快照记录的存储配置取凭据。
type attachmentCredentialResolver func(context.Context, AttachmentObjectLocator) (s3Credentials, error)

type attachmentCredentialResolution struct {
	Credentials s3Credentials
	Err         error
}

func signAttachmentSignTargets(ctx context.Context, tenantId string, targets []attachmentSignTarget, resolveCredentials attachmentCredentialResolver) (map[int64]*model.AttachmentSignURLOutput, error) {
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
		switch driver {
		case "local":
			signedURL, err = buildLocalAttachmentDownloadURL(ctx, tenantId, target.ID, expiresAt, target.Disposition)
		case "s3", "minio", "oss":
			resolution, exists := credentialByRef[target.Locator.CredentialRef]
			if !exists {
				resolution.Credentials, resolution.Err = resolveCredentials(ctx, target.Locator)
				credentialByRef[target.Locator.CredentialRef] = resolution
			}
			if resolution.Err != nil {
				err = resolution.Err
			} else {
				signedURL, err = buildAttachmentPresignedURLFromLocator(target.Locator, resolution.Credentials, attachmentResponseQuery(target), expires, now)
			}
		default:
			err = gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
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

// attachmentDriverFor 返回按该存储配置读写对象的驱动。
func attachmentDriverFor(config storageConfig) (attachmentStorageDriver, error) {
	switch config.Driver {
	case "local":
		return localAttachmentStorage{config: config}, nil
	case "s3", "minio":
		return s3AttachmentStorage{config: config}, nil
	case "oss":
		return ossAttachmentStorage{config: config}, nil
	default:
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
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

func (s localAttachmentStorage) Plan(ctx context.Context, tenantId string, attachmentId int64, source attachmentUploadSource) (*storedAttachmentObject, AttachmentObjectLocator, error) {
	if err := validateAttachmentTenantSegment(tenantId); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	if err := checkPlannedUploadSize(ctx, source); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}

	originalName := sanitizeUploadFilename(source.name)
	if !source.generatedByServer {
		allowedExtensions, err := uploadAllowedExtensionsStrict(ctx)
		if err != nil {
			return nil, AttachmentObjectLocator{}, err
		}
		if err := validateUploadExtension(originalName, allowedExtensions); err != nil {
			return nil, AttachmentObjectLocator{}, err
		}
	}

	canonicalRoot, err := canonicalAttachmentPath(s.config.LocalPath)
	if err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	if filepath.Dir(canonicalRoot) == canonicalRoot {
		return nil, AttachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件存储目录不能是文件系统根目录")
	}
	dateDir := time.Now().Format("20060102")
	dstDir := gfile.Join(canonicalRoot, tenantId, dateDir)
	extWithDot := strings.ToLower(filepath.Ext(originalName))
	savedName := fmt.Sprintf("%d%s", attachmentId, extWithDot)

	ext := strings.TrimPrefix(extWithDot, ".")
	path := gfile.Join(dstDir, savedName)
	object := &storedAttachmentObject{
		Name:     originalName,
		Url:      "",
		Size:     source.size,
		Ext:      ext,
		MimeType: source.mimeType,
		Driver:   "local",
		Path:     path,
	}
	locator := AttachmentObjectLocator{
		Version:       attachmentLocatorVersion,
		Driver:        "local",
		Path:          path,
		LocalRoot:     canonicalRoot,
		CredentialRef: storageCredentialRef(s.config.Id),
	}
	return object, locator, nil
}

func (localAttachmentStorage) Save(_ context.Context, object *storedAttachmentObject, _ AttachmentObjectLocator, source attachmentUploadSource) error {
	return saveAttachmentSource(source, object.Path)
}

func saveMultipartFile(file *multipart.FileHeader, destinationPath string) (err error) {
	return saveAttachmentSource(multipartFileUploadSource(file), destinationPath)
}

func saveAttachmentSource(source attachmentUploadSource, destinationPath string) (err error) {
	if err = os.MkdirAll(filepath.Dir(destinationPath), 0o750); err != nil {
		return gerror.Wrap(err, "创建本地附件目录失败")
	}
	reader, err := source.open()
	if err != nil {
		return gerror.Wrap(err, "打开上传文件失败")
	}
	defer reader.Close()

	// 新上传的附件独占创建，不覆盖已有文件。迁移复制的是同一个附件，中断或往返迁移会在同一路径留下
	// 上次的文件，先写同目录的临时文件再替换，否则每次重试都失败直到迁移停止。
	writePath := destinationPath
	var destination *os.File
	if source.relocating {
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
		return gerror.Wrap(err, "创建本地附件失败")
	}
	completed := false
	defer func() {
		if !completed {
			_ = destination.Close()
			_ = os.Remove(writePath)
		}
	}()
	written, err := io.Copy(destination, io.LimitReader(reader, source.size+1))
	if err != nil {
		return gerror.Wrap(err, "保存本地附件失败")
	}
	if written != source.size {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "上传文件大小不一致")
	}
	if err = destination.Close(); err != nil {
		return gerror.Wrap(err, "关闭本地附件失败")
	}
	if writePath != destinationPath {
		if err = os.Rename(writePath, destinationPath); err != nil {
			return gerror.Wrap(err, "保存本地附件失败")
		}
	}
	completed = true
	return nil
}

func (s s3AttachmentStorage) Plan(ctx context.Context, tenantId string, attachmentId int64, source attachmentUploadSource) (*storedAttachmentObject, AttachmentObjectLocator, error) {
	object, err := planRemoteUploadObject(ctx, tenantId, attachmentId, source, s.config.Driver)
	if err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	endpoint, bucket, region := s.config.Endpoint, s.config.Bucket, s.config.Region
	if endpoint == "" || bucket == "" {
		return nil, AttachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储配置不完整")
	}
	if _, err := credentialsForStorage(ctx, s.config); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	object.Url = ObjectStoragePublicURL(s.config.PublicBaseUrl, object.Path)
	if object.Url == object.Path {
		object.Url = fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(object.Path))
	}
	locator := AttachmentObjectLocator{
		Version:       attachmentLocatorVersion,
		Driver:        s.config.Driver,
		Path:          object.Path,
		Endpoint:      endpoint,
		Bucket:        bucket,
		Region:        region,
		CredentialRef: storageCredentialRef(s.config.Id),
	}
	return object, locator, nil
}

func (s s3AttachmentStorage) Save(ctx context.Context, object *storedAttachmentObject, locator AttachmentObjectLocator, source attachmentUploadSource) error {
	creds, err := credentialsForStorage(ctx, s.config)
	if err != nil {
		return err
	}
	staged, payloadHash, cleanup, err := stageAttachmentUpload(source)
	if err != nil {
		return err
	}
	defer cleanup()
	httpReq, err := newAttachmentObjectPutRequest(ctx, locator, object, staged)
	if err != nil {
		return err
	}
	signS3RequestWithPayloadHash(httpReq, payloadHash, locator.Region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now().UTC())
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("对象存储上传失败: %s %s", resp.Status, string(raw))
	}
	return nil
}

func (s ossAttachmentStorage) Plan(ctx context.Context, tenantId string, attachmentId int64, source attachmentUploadSource) (*storedAttachmentObject, AttachmentObjectLocator, error) {
	object, err := planRemoteUploadObject(ctx, tenantId, attachmentId, source, "oss")
	if err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	endpoint, bucket := s.config.Endpoint, s.config.Bucket
	if endpoint == "" || bucket == "" {
		return nil, AttachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 配置不完整")
	}
	if _, err := credentialsForStorage(ctx, s.config); err != nil {
		return nil, AttachmentObjectLocator{}, err
	}
	object.Url = ObjectStoragePublicURL(s.config.PublicBaseUrl, object.Path)
	if object.Url == object.Path {
		object.Url = fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(object.Path))
	}
	locator := AttachmentObjectLocator{
		Version:       attachmentLocatorVersion,
		Driver:        "oss",
		Path:          object.Path,
		Endpoint:      endpoint,
		Bucket:        bucket,
		CredentialRef: storageCredentialRef(s.config.Id),
	}
	return object, locator, nil
}

func (s ossAttachmentStorage) Save(ctx context.Context, object *storedAttachmentObject, locator AttachmentObjectLocator, source attachmentUploadSource) error {
	creds, err := credentialsForStorage(ctx, s.config)
	if err != nil {
		return err
	}
	accessKey, secretKey := creds.AccessKey, creds.SecretKey
	staged, _, cleanup, err := stageAttachmentUpload(source)
	if err != nil {
		return err
	}
	defer cleanup()
	httpReq, err := newAttachmentObjectPutRequest(ctx, locator, object, staged)
	if err != nil {
		return err
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	SignOssRequest(httpReq, locator.Bucket, locator.Path, httpReq.Header.Get("Content-Type"), date, accessKey, secretKey)
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("OSS 上传失败: %s %s", resp.Status, string(raw))
	}
	return nil
}

// newAttachmentObjectPutRequest 构造写入 S3、MinIO、OSS 对象的 PUT 请求（签名由调用方按驱动添加）。
// 对象登记的 Content-Type 只对可预览的安全类型保留原类型，其余（包括按内容识别为 text/html 的未登记扩展名）
// 一律存为 application/octet-stream：桶公开读或有人直接访问对象地址时，也不会被浏览器当网页打开。
func newAttachmentObjectPutRequest(ctx context.Context, locator AttachmentObjectLocator, object *storedAttachmentObject, body io.Reader) (*http.Request, error) {
	targetURL := fmt.Sprintf("%s/%s/%s", locator.Endpoint, locator.Bucket, EscapeObjectKey(locator.Path))
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, body)
	if err != nil {
		return nil, err
	}
	request.ContentLength = object.Size
	request.Header.Set("Content-Type", attachmentServedContentType(object.MimeType))
	request.Header.Set("Content-Length", fmt.Sprintf("%d", object.Size))
	return request, nil
}

// maxSingleObjectPutBytes 是 S3、OSS 单次 PUT 允许的最大对象，这里不做分片上传。
const maxSingleObjectPutBytes int64 = 5 << 30

var errObjectExceedsSinglePut = gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "对象存储单个文件最大 5 GB")

func planRemoteUploadObject(ctx context.Context, tenantId string, attachmentId int64, source attachmentUploadSource, driver string) (*storedAttachmentObject, error) {
	if err := validateAttachmentTenantSegment(tenantId); err != nil {
		return nil, err
	}
	if source.size > maxSingleObjectPutBytes {
		return nil, errObjectExceedsSinglePut
	}
	if err := checkPlannedUploadSize(ctx, source); err != nil {
		return nil, err
	}
	originalName := sanitizeUploadFilename(source.name)
	if !source.generatedByServer {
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
	return &storedAttachmentObject{
		Name:     originalName,
		Size:     source.size,
		Ext:      ext,
		MimeType: source.mimeType,
		Driver:   driver,
		Path:     key,
	}, nil
}

func stageMultipartUpload(file *multipart.FileHeader) (*os.File, string, func(), error) {
	return stageAttachmentUpload(multipartFileUploadSource(file))
}

func stageAttachmentUpload(source attachmentUploadSource) (*os.File, string, func(), error) {
	openedFile, err := source.open()
	if err != nil {
		return nil, "", nil, err
	}
	defer openedFile.Close()

	staged, err := os.CreateTemp("", "vogo-attachment-*")
	if err != nil {
		return nil, "", nil, err
	}
	cleanupOnError := func() {
		_ = staged.Close()
		_ = os.Remove(staged.Name())
	}
	hasher := sha256.New()
	written, err := io.CopyBuffer(io.MultiWriter(staged, hasher), io.LimitReader(openedFile, source.size+1), make([]byte, 32*1024))
	if err != nil {
		cleanupOnError()
		return nil, "", nil, err
	}
	if written != source.size {
		cleanupOnError()
		return nil, "", nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "上传文件大小不一致")
	}
	if _, err := staged.Seek(0, io.SeekStart); err != nil {
		cleanupOnError()
		return nil, "", nil, err
	}
	cleanup := func() {
		_ = staged.Close()
		_ = os.Remove(staged.Name())
	}
	return staged, hex.EncodeToString(hasher.Sum(nil)), cleanup, nil
}

func validateAttachmentTenantSegment(tenantId string) error {
	tenantId = strings.TrimSpace(tenantId)
	if tenantId == "" || tenantId == "." || tenantId == ".." || filepath.IsAbs(tenantId) || !attachmentTenantSegmentPattern.MatchString(tenantId) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户标识不能用于附件存储路径")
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

func EscapeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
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

func buildS3PresignedGetURL(endpoint, bucket, key, region, accessKey, secretKey string, expires int64, now time.Time) (string, error) {
	return buildS3PresignedGetURLWithToken(endpoint, bucket, key, region, accessKey, secretKey, "", expires, now)
}

func buildS3PresignedGetURLWithToken(endpoint, bucket, key, region, accessKey, secretKey, sessionToken string, expires int64, now time.Time) (string, error) {
	return buildS3PresignedGetURLWithResponse(endpoint, bucket, key, region, accessKey, secretKey, sessionToken, nil, expires, now)
}

// buildS3PresignedGetURLWithResponse 生成预签名链接；response 中的 response-* 参数参与签名，用于指定下载文件名或预览类型。
func buildS3PresignedGetURLWithResponse(endpoint, bucket, key, region, accessKey, secretKey, sessionToken string, response url.Values, expires int64, now time.Time) (string, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	region = strings.TrimSpace(region)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	sessionToken = strings.TrimSpace(sessionToken)
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if endpoint == "" || bucket == "" || key == "" || region == "" || accessKey == "" || secretKey == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储签名配置不完整")
	}
	expires = normalizeAttachmentSignExpires(expires)
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(key))
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return "", err
	}
	date := now.UTC().Format("20060102")
	amzDate := now.UTC().Format("20060102T150405Z")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, region)
	query := url.Values{}
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", accessKey+"/"+scope)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", fmt.Sprintf("%d", expires))
	query.Set("X-Amz-SignedHeaders", "host")
	if sessionToken != "" {
		query.Set("X-Amz-Security-Token", sessionToken)
	}
	for name, values := range response {
		query[name] = values
	}
	// SigV4 要求空格编码为 %20，不能用表单编码的 +。
	parsed.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")

	canonicalHeaders := fmt.Sprintf("host:%s\n", parsed.Host)
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		parsed.EscapedPath(),
		parsed.RawQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	canonicalHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(canonicalHash[:]),
	}, "\n")
	signature := hex.EncodeToString(hmacSha256(s3SigningKey(secretKey, date, region), stringToSign))
	query.Set("X-Amz-Signature", signature)
	parsed.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	return parsed.String(), nil
}

func buildOssPresignedGetURL(endpoint, bucket, key, accessKey, secretKey string, expires int64, now time.Time) (string, error) {
	return buildOssPresignedGetURLWithResponse(endpoint, bucket, key, accessKey, secretKey, nil, expires, now)
}

// buildOssPresignedGetURLWithResponse 生成 OSS 预签名链接；response-* 参数按 OSS 规则作为子资源参与签名。
func buildOssPresignedGetURLWithResponse(endpoint, bucket, key, accessKey, secretKey string, response url.Values, expires int64, now time.Time) (string, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if endpoint == "" || bucket == "" || key == "" || accessKey == "" || secretKey == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 签名配置不完整")
	}
	expiresAt := now.UTC().Unix() + normalizeAttachmentSignExpires(expires)
	resource := fmt.Sprintf("/%s/%s", bucket, key)
	if len(response) > 0 {
		names := make([]string, 0, len(response))
		for name := range response {
			names = append(names, name)
		}
		sort.Strings(names)
		parts := make([]string, 0, len(names))
		for _, name := range names {
			parts = append(parts, name+"="+response.Get(name))
		}
		resource += "?" + strings.Join(parts, "&")
	}
	stringToSign := strings.Join([]string{http.MethodGet, "", "", fmt.Sprintf("%d", expiresAt), resource}, "\n")
	mac := hmac.New(sha1.New, []byte(secretKey))
	mac.Write([]byte(stringToSign))

	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(key))
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("OSSAccessKeyId", accessKey)
	query.Set("Expires", fmt.Sprintf("%d", expiresAt))
	query.Set("Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	for name, values := range response {
		query[name] = values
	}
	// 与 OSS SDK 一致把空格编码为 %20，响应头参数里的空格才能按签名时的原值解码。
	parsed.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	return parsed.String(), nil
}

func SignS3Request(req *http.Request, body []byte, region, accessKey, secretKey string, now time.Time) {
	SignS3RequestWithToken(req, body, region, accessKey, secretKey, "", now)
}

func SignS3RequestWithToken(req *http.Request, body []byte, region, accessKey, secretKey, sessionToken string, now time.Time) {
	payloadHashBytes := sha256.Sum256(body)
	signS3RequestWithPayloadHash(req, hex.EncodeToString(payloadHashBytes[:]), region, accessKey, secretKey, sessionToken, now)
}

func signS3RequestWithPayloadHash(req *http.Request, payloadHash, region, accessKey, secretKey, sessionToken string, now time.Time) {
	// 签名时间必须是 UTC，系统时区不是 UTC 时调用方传入的本地时间也在这里统一转换。
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if strings.TrimSpace(sessionToken) != "" {
		req.Header.Set("X-Amz-Security-Token", strings.TrimSpace(sessionToken))
	}

	canonicalHeaderParts := []string{
		fmt.Sprintf("host:%s", req.URL.Host),
		fmt.Sprintf("x-amz-content-sha256:%s", payloadHash),
		fmt.Sprintf("x-amz-date:%s", amzDate),
	}
	signedHeaderParts := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if strings.TrimSpace(sessionToken) != "" {
		canonicalHeaderParts = append(canonicalHeaderParts, "x-amz-security-token:"+strings.TrimSpace(sessionToken))
		signedHeaderParts = append(signedHeaderParts, "x-amz-security-token")
	}
	canonicalHeaders := strings.Join(canonicalHeaderParts, "\n") + "\n"
	signedHeaders := strings.Join(signedHeaderParts, ";")
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	canonicalHash := sha256.Sum256([]byte(canonicalRequest))
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(canonicalHash[:]),
	}, "\n")
	signingKey := s3SigningKey(secretKey, date, region)
	signature := hex.EncodeToString(hmacSha256(signingKey, stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, signature,
	))
}

func s3SigningKey(secretKey, date, region string) []byte {
	kDate := hmacSha256([]byte("AWS4"+secretKey), date)
	kRegion := hmacSha256(kDate, region)
	kService := hmacSha256(kRegion, "s3")
	return hmacSha256(kService, "aws4_request")
}

func hmacSha256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func SignOssRequest(req *http.Request, bucket, key, contentType, date, accessKey, secretKey string) {
	resource := fmt.Sprintf("/%s/%s", bucket, key)
	stringToSign := strings.Join([]string{req.Method, "", contentType, date, resource}, "\n")
	mac := hmac.New(sha1.New, []byte(secretKey))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	req.Header.Set("Authorization", "OSS "+accessKey+":"+signature)
}

// attachmentDeleteQueueError 返回在业务队列里展示的简短原因。队列对租户可见，存储服务的原始响应
// （AccessKeyId、桶地址）和本地路径只写服务端日志。
func attachmentDeleteQueueError(ctx context.Context, err error) string {
	if err == nil {
		return ""
	}
	g.Log().Warningf(ctx, "附件清理失败 error=%s", safelog.DiagnosticError(err))
	message := err.Error()
	if match := attachmentStorageStatusPattern.FindStringSubmatch(message); match != nil {
		return "存储服务拒绝删除（HTTP " + match[1] + "），详情见服务端日志"
	}
	if strings.Contains(message, "删除本地附件失败") {
		return "本地文件删除失败，详情见服务端日志"
	}
	return "文件清理失败，详情见服务端日志"
}

var attachmentStorageStatusPattern = regexp.MustCompile(`删除失败: (\d{3})\b`)

func deleteLocalAttachmentObject(path, uploadRoot string) error {
	if strings.TrimSpace(uploadRoot) == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件存储目录不能为空")
	}
	rootPath, err := canonicalAttachmentPath(uploadRoot)
	if err != nil {
		return gerror.Wrap(err, "解析本地附件存储目录失败")
	}
	if filepath.Dir(rootPath) == rootPath {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件存储目录不能是文件系统根目录")
	}
	targetPath, err := canonicalAttachmentPath(path)
	if err != nil {
		return gerror.Wrap(err, "解析本地附件路径失败")
	}
	relativePath, err := filepath.Rel(rootPath, targetPath)
	if err != nil {
		return gerror.Wrap(err, "校验本地附件路径失败")
	}
	if relativePath == "." || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件路径超出存储目录")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return gerror.Wrap(err, "删除本地附件失败")
	}
	return nil
}

// canonicalAttachmentPath resolves symlinks in the deepest existing ancestor,
// so a missing target below a symlinked directory is still checked against the
// real upload root before deletion.
func canonicalAttachmentPath(path string) (string, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件路径不能为空")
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

func executeS3Delete(ctx context.Context, endpoint, bucket, region, key string, creds s3Credentials) error {
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	SignS3RequestWithToken(httpReq, nil, region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now().UTC())
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("对象存储删除失败: %s %s", resp.Status, string(raw))
}

func resolveS3CredentialsFallback(ctx context.Context, creds s3Credentials) (s3Credentials, error) {
	if creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds = s3CredentialsFromEnv(); creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds, err := s3CredentialsFromContainer(ctx); err == nil && creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds, err := s3CredentialsFromIMDS(ctx); err == nil && creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	return s3Credentials{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "S3 凭证不存在，请配置 AK/SK 或使用云上 Role")
}

func s3CredentialsFromEnv() s3Credentials {
	return s3Credentials{
		AccessKey:    strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretKey:    strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken: strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}
}

func s3CredentialsFromContainer(ctx context.Context) (s3Credentials, error) {
	uri := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_FULL_URI"))
	if uri == "" {
		relative := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"))
		if relative == "" {
			return s3Credentials{}, gerror.New("container credential uri empty")
		}
		uri = "http://169.254.170.2" + relative
	}
	return fetchS3CredentialJSON(ctx, uri, map[string]string{
		"Authorization": strings.TrimSpace(os.Getenv("AWS_CONTAINER_AUTHORIZATION_TOKEN")),
	})
}

func s3CredentialsFromIMDS(ctx context.Context) (s3Credentials, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tokenReq, err := http.NewRequestWithContext(requestCtx, http.MethodPut, "http://169.254.169.254/latest/api/token", nil)
	if err != nil {
		return s3Credentials{}, err
	}
	tokenReq.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	tokenResp, err := http.DefaultClient.Do(tokenReq)
	if err != nil {
		return s3Credentials{}, err
	}
	defer tokenResp.Body.Close()
	if tokenResp.StatusCode < 200 || tokenResp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("IMDS token 获取失败: %s", tokenResp.Status)
	}
	tokenBytes, err := io.ReadAll(io.LimitReader(tokenResp.Body, 2048))
	if err != nil {
		return s3Credentials{}, err
	}
	token := strings.TrimSpace(string(tokenBytes))

	roleReq, err := http.NewRequestWithContext(requestCtx, http.MethodGet, "http://169.254.169.254/latest/meta-data/iam/security-credentials/", nil)
	if err != nil {
		return s3Credentials{}, err
	}
	roleReq.Header.Set("X-aws-ec2-metadata-token", token)
	roleResp, err := http.DefaultClient.Do(roleReq)
	if err != nil {
		return s3Credentials{}, err
	}
	defer roleResp.Body.Close()
	if roleResp.StatusCode < 200 || roleResp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("IMDS role 获取失败: %s", roleResp.Status)
	}
	roleBytes, err := io.ReadAll(io.LimitReader(roleResp.Body, 2048))
	if err != nil {
		return s3Credentials{}, err
	}
	roleName := strings.TrimSpace(strings.Split(string(roleBytes), "\n")[0])
	if roleName == "" {
		return s3Credentials{}, gerror.New("IMDS role 为空")
	}
	return fetchS3CredentialJSON(requestCtx, "http://169.254.169.254/latest/meta-data/iam/security-credentials/"+url.PathEscape(roleName), map[string]string{
		"X-aws-ec2-metadata-token": token,
	})
}

func fetchS3CredentialJSON(ctx context.Context, uri string, headers map[string]string) (s3Credentials, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, uri, nil)
	if err != nil {
		return s3Credentials{}, err
	}
	for key, value := range headers {
		if strings.TrimSpace(value) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return s3Credentials{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("S3 临时凭证获取失败: %s", resp.Status)
	}
	var body awsCredentialResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body); err != nil {
		return s3Credentials{}, err
	}
	return s3Credentials{
		AccessKey:    strings.TrimSpace(body.AccessKeyID),
		SecretKey:    strings.TrimSpace(body.SecretAccessKey),
		SessionToken: strings.TrimSpace(body.Token),
	}, nil
}

func executeOssDelete(ctx context.Context, endpoint, bucket, key, accessKey, secretKey string) error {
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, EscapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	SignOssRequest(httpReq, bucket, key, "", date, accessKey, secretKey)
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("OSS 删除失败: %s %s", resp.Status, string(raw))
}

func ValidateRemoteDeleteTarget(endpoint, bucket, key string) error {
	if strings.TrimSpace(endpoint) == "" || strings.TrimSpace(bucket) == "" || strings.TrimSpace(key) == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储删除配置不完整")
	}
	return nil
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
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件大小超过限制")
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
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件类型不允许上传")
}

// checkPlannedUploadSize 按租户的上传大小上限检查文件；迁移已有附件沿用原文件，系统生成的文件（例如导出）
// 由各自的上限控制，都不按上传上限拒绝。
func checkPlannedUploadSize(ctx context.Context, source attachmentUploadSource) error {
	if source.relocating || source.generatedByServer {
		return nil
	}
	maxSizeMb, err := attachmentRuntimeInt64Strict(ctx, "upload.maxSizeMb", 100)
	if err != nil {
		return err
	}
	return validateUploadSize(source.size, maxSizeMb)
}
