package attachment

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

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
		outputs[target.ID] = &model.AttachmentSignURLOutput{Name: target.Name, URL: signedURL, ExpiresAt: expiresAt}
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

func normalizeAttachmentSignExpires(expires int64) int64 {
	if expires <= 0 {
		return 300
	}
	if expires > 3600 {
		return 3600
	}
	return expires
}
