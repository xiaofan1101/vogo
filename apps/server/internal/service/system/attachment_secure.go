package system

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/outboundhttp"
	"vogo/internal/tenancy"
	"vogo/utility"
)

const (
	localAttachmentDownloadTokenVersion = 1
	localAttachmentDownloadRoute        = "/api/v1/attachment/download"
	attachmentLocatorVersion            = 1
	attachmentLocatorMaxBytes           = 16 * 1024
	attachmentQueueStatusProvisioning   = "provisioning"
	attachmentQueueStatusPending        = "pending"
	attachmentQueueStatusProcessing     = "processing"
	AttachmentQueueStatusDone           = "done"
	// attachmentProvisioningStaleAfter 是一次上传最长允许的耗时；最大 5 GB 的文件在慢速网络下也要能传完，
	// 超过后才视为中断的上传，由补偿流程清理对象。
	attachmentProvisioningStaleAfter = 6 * time.Hour
	attachmentDeleteLeaseDuration    = 5 * time.Minute
)

type localAttachmentDownloadTokenPayload struct {
	Version      int    `json:"v"`
	TenantID     string `json:"tenantId"`
	AttachmentID int64  `json:"attachmentId"`
	ExpiresAt    int64  `json:"exp"`
	// Disposition 为空时按下载处理。
	Disposition string `json:"d,omitempty"`
}

type AttachmentObjectLocator struct {
	Version       int    `json:"v"`
	Driver        string `json:"driver"`
	Path          string `json:"path"`
	LocalRoot     string `json:"localRoot,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
	Bucket        string `json:"bucket,omitempty"`
	Region        string `json:"region,omitempty"`
	CredentialRef string `json:"credentialRef,omitempty"`
}

func encodeLocalAttachmentDownloadToken(key []byte, tenantID string, attachmentID, expiresAt int64, disposition string) (string, error) {
	if len(key) == 0 || validateAttachmentTenantSegment(tenantID) != nil || attachmentID <= 0 || expiresAt <= 0 {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件下载凭证参数无效")
	}
	payload, err := json.Marshal(localAttachmentDownloadTokenPayload{
		Version:      localAttachmentDownloadTokenVersion,
		TenantID:     tenantID,
		AttachmentID: attachmentID,
		ExpiresAt:    expiresAt,
		Disposition:  disposition,
	})
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func decodeLocalAttachmentDownloadToken(key []byte, token string, now time.Time) (localAttachmentDownloadTokenPayload, error) {
	denied := func() (localAttachmentDownloadTokenPayload, error) {
		return localAttachmentDownloadTokenPayload{}, attachmentDownloadDeniedError()
	}
	if len(key) == 0 || len(token) == 0 || len(token) > 4096 {
		return denied()
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return denied()
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return denied()
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return denied()
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(payloadBytes)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return denied()
	}
	var payload localAttachmentDownloadTokenPayload
	decoder := json.NewDecoder(bytes.NewReader(payloadBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return denied()
	}
	if decoder.Decode(&struct{}{}) != io.EOF || payload.Version != localAttachmentDownloadTokenVersion || validateAttachmentTenantSegment(payload.TenantID) != nil || payload.AttachmentID <= 0 || payload.ExpiresAt <= now.UTC().Unix() {
		return denied()
	}
	return payload, nil
}

func attachmentDownloadDeniedError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "附件下载凭证无效或已过期")
}

func buildLocalAttachmentDownloadURL(ctx context.Context, tenantID string, attachmentID, expiresAt int64, disposition string) (string, error) {
	key, err := utility.AttachmentDownloadSigningKey(ctx)
	if err != nil {
		return "", err
	}
	token, err := encodeLocalAttachmentDownloadToken(key, tenantID, attachmentID, expiresAt, disposition)
	if err != nil {
		return "", err
	}
	return localAttachmentDownloadRoute + "?token=" + url.QueryEscape(token), nil
}

// ResolveLocalDownload validates the opaque short-lived token, then performs a
// tenant-scoped lookup before returning a canonical local file path.
func (s *sAttachment) ResolveLocalDownload(ctx context.Context, token string) (*model.AttachmentDownloadOutput, error) {
	key, err := utility.AttachmentDownloadSigningKey(ctx)
	if err != nil {
		return nil, err
	}
	payload, err := decodeLocalAttachmentDownloadToken(key, token, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	var target localAttachmentDownloadTarget
	err = tenancy.Service().WithTenantContext(ctx, payload.TenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadLocalAttachmentDownloadTargetTx(ctx, tx, payload.TenantID, payload.AttachmentID)
		return err
	})
	if err != nil {
		return nil, err
	}
	path, err := ResolveLocalAttachmentDownloadPath(target.Path, target.LocalRoot, payload.TenantID)
	if err != nil {
		return nil, attachmentDownloadDeniedError()
	}
	disposition := payload.Disposition
	if disposition == "" {
		disposition = attachmentDispositionDownload
	}
	header, contentType := attachmentResponse(attachmentSignTarget{Name: target.Name, MimeType: target.MimeType, Disposition: disposition})
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &model.AttachmentDownloadOutput{Path: path, Disposition: header, ContentType: contentType}, nil
}

type localAttachmentDownloadTarget struct {
	Path      string
	LocalRoot string
	Name      string
	MimeType  string
}

func (s *sAttachment) loadLocalAttachmentDownloadTargetTx(ctx context.Context, tx gdb.TX, tenantID string, attachmentID int64) (localAttachmentDownloadTarget, error) {
	var attachment struct {
		ID       int64  `json:"id"`
		Driver   string `json:"driver"`
		Path     string `json:"path"`
		Name     string `json:"name"`
		MimeType string `json:"mime_type"`
	}
	if err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Fields("id, driver, path, name, mime_type").
		Where(do.SysAttachment{Id: attachmentID, TenantId: tenantID}).
		Scan(&attachment); err != nil && !dbmodel.IsNoRows(err) {
		return localAttachmentDownloadTarget{}, err
	}
	if attachment.ID == 0 || strings.ToLower(strings.TrimSpace(attachment.Driver)) != "local" {
		return localAttachmentDownloadTarget{}, attachmentDownloadDeniedError()
	}
	var queueItem struct {
		URL string `json:"url"`
	}
	if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
		Fields("url").
		Where(do.SysAttachmentDeleteQueue{TenantId: tenantID, AttachmentId: attachment.ID}).
		Order("created_at DESC").
		Limit(1).
		Scan(&queueItem); err != nil && !dbmodel.IsNoRows(err) {
		return localAttachmentDownloadTarget{}, err
	}
	locator, err := AttachmentLocatorFromSnapshot(queueItem.URL, attachment.Driver, attachment.Path)
	if err != nil {
		return localAttachmentDownloadTarget{}, attachmentDownloadDeniedError()
	}
	return localAttachmentDownloadTarget{Path: attachment.Path, LocalRoot: locator.LocalRoot, Name: attachment.Name, MimeType: attachment.MimeType}, nil
}

func localAttachmentRootFromLocator(rawLocator, attachmentPath string) (string, bool) {
	locator, err := decodeAttachmentObjectLocator(rawLocator)
	if err != nil || strings.ToLower(locator.Driver) != "local" || locator.Path != attachmentPath || strings.TrimSpace(locator.LocalRoot) == "" {
		return "", false
	}
	return locator.LocalRoot, true
}

func ResolveLocalAttachmentDownloadPath(path, uploadRoot, tenantID string) (string, error) {
	if err := validateAttachmentTenantSegment(tenantID); err != nil {
		return "", err
	}
	rootPath, err := canonicalAttachmentPath(uploadRoot)
	if err != nil {
		return "", err
	}
	if filepath.Dir(rootPath) == rootPath {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件存储目录不能是文件系统根目录")
	}
	tenantRoot, err := canonicalAttachmentPath(filepath.Join(rootPath, tenantID))
	if err != nil {
		return "", err
	}
	if err := ensureAttachmentPathInsideRoot(tenantRoot, rootPath); err != nil {
		return "", err
	}
	targetPath, err := canonicalAttachmentPath(path)
	if err != nil {
		return "", err
	}
	if err := ensureAttachmentPathInsideRoot(targetPath, tenantRoot); err != nil {
		return "", err
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件不是普通文件")
	}
	return targetPath, nil
}

func ensureAttachmentPathInsideRoot(targetPath, rootPath string) error {
	relativePath, err := filepath.Rel(rootPath, targetPath)
	if err != nil {
		return err
	}
	if relativePath == "." || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件路径超出租户存储目录")
	}
	return nil
}

func encodeAttachmentObjectLocator(locator AttachmentObjectLocator) (string, error) {
	if locator.Version == 0 {
		locator.Version = attachmentLocatorVersion
	}
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(locator)
	if err != nil {
		return "", err
	}
	if len(encoded) > attachmentLocatorMaxBytes {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储定位快照过大")
	}
	return string(encoded), nil
}

func decodeAttachmentObjectLocator(raw string) (AttachmentObjectLocator, error) {
	if len(raw) == 0 || len(raw) > attachmentLocatorMaxBytes {
		return AttachmentObjectLocator{}, gerror.New("附件存储定位快照无效")
	}
	var locator AttachmentObjectLocator
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&locator); err != nil {
		return AttachmentObjectLocator{}, err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return AttachmentObjectLocator{}, gerror.New("附件存储定位快照无效")
	}
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return AttachmentObjectLocator{}, err
	}
	return locator, nil
}

func validateAttachmentObjectLocator(locator AttachmentObjectLocator) error {
	driver := strings.ToLower(strings.TrimSpace(locator.Driver))
	if locator.Version != attachmentLocatorVersion || strings.TrimSpace(locator.Path) == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储定位快照无效")
	}
	switch driver {
	case "local":
		if strings.TrimSpace(locator.LocalRoot) == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件定位快照无效")
		}
	case "s3", "minio", "oss":
		if strings.TrimSpace(locator.Endpoint) == "" || strings.TrimSpace(locator.Bucket) == "" || strings.TrimSpace(locator.CredentialRef) == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "对象存储定位快照无效")
		}
	default:
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
	return nil
}

func attachmentLocatorMatchesObject(locator AttachmentObjectLocator, driver, path string) bool {
	return strings.EqualFold(strings.TrimSpace(locator.Driver), strings.TrimSpace(driver)) && locator.Path == path
}

func AttachmentLocatorFromSnapshot(rawLocator, driver, path string) (AttachmentObjectLocator, error) {
	locator, err := decodeAttachmentObjectLocator(strings.TrimSpace(rawLocator))
	if err != nil {
		return AttachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", err), "附件存储定位快照损坏")
	}
	if !attachmentLocatorMatchesObject(locator, driver, path) {
		return AttachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储定位快照与元数据不一致")
	}
	return locator, nil
}

func buildAttachmentPresignedURLFromLocator(locator AttachmentObjectLocator, creds s3Credentials, response url.Values, expires int64, now time.Time) (string, error) {
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return "", err
	}
	switch strings.ToLower(strings.TrimSpace(locator.Driver)) {
	case "s3", "minio":
		return buildS3PresignedGetURLWithResponse(locator.Endpoint, locator.Bucket, locator.Path, locator.Region, creds.AccessKey, creds.SecretKey, creds.SessionToken, response, expires, now)
	case "oss":
		return buildOssPresignedGetURLWithResponse(locator.Endpoint, locator.Bucket, locator.Path, creds.AccessKey, creds.SecretKey, response, expires, now)
	default:
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件必须使用服务端短期下载凭证")
	}
}

// StorageCredentials 是存储访问凭据；OSS 不使用 SessionToken。
type StorageCredentials = s3Credentials

// ResolveStorageCredentials 按附件定位快照记录的存储配置取凭据，供回收站校验对象是否仍在。
func ResolveStorageCredentials(ctx context.Context, locator AttachmentObjectLocator) (StorageCredentials, error) {
	return resolveStorageCredentials(ctx, locator)
}

func resolveStorageCredentials(ctx context.Context, locator AttachmentObjectLocator) (s3Credentials, error) {
	id, ok := storageConfigIdFromRef(locator.CredentialRef)
	if !ok {
		return s3Credentials{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储配置无效")
	}
	config, err := loadStorageConfig(ctx, id)
	if err != nil {
		return s3Credentials{}, err
	}
	return credentialsForStorage(ctx, config)
}

// credentialsForStorage 返回存储配置的凭据：S3 / MinIO 未填写密钥时使用环境变量或云上角色，OSS 必须填写。
func credentialsForStorage(ctx context.Context, config storageConfig) (s3Credentials, error) {
	switch config.Driver {
	case "s3", "minio":
		return resolveS3CredentialsFallback(ctx, s3Credentials{AccessKey: config.AccessKey, SecretKey: config.SecretKey})
	case "oss":
		if config.AccessKey == "" || config.SecretKey == "" {
			return s3Credentials{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 凭证配置不完整")
		}
		return s3Credentials{AccessKey: config.AccessKey, SecretKey: config.SecretKey}, nil
	default:
		return s3Credentials{}, nil
	}
}

func withAttachmentTenantTransaction(ctx context.Context, tenantID string, propagation gdb.Propagation, fn func(context.Context, gdb.TX) error) error {
	scope, err := tenancy.Service().GetTenantScope(ctx, tenantID)
	if err != nil {
		return err
	}
	schemaName, err := tenancy.ResolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// ensureTenantObjectKey 对象键按「租户 ID/日期/文件」生成。删除前确认对象属于当前租户，
// 与本地存储限定在租户目录下一致；克隆恢复出来的租户会带着源租户的对象键，不能删到源租户的对象。
func ensureTenantObjectKey(key, tenantID string) error {
	segments := strings.Split(key, "/")
	if tenantID == "" || len(segments) < 2 || segments[0] != tenantID || slices.ContainsFunc(segments, func(segment string) bool {
		return segment == "" || segment == "." || segment == ".."
	}) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "附件对象不属于当前租户，拒绝删除")
	}
	return nil
}

func deleteAttachmentObjectByLocatorOutsideTransaction(ctx context.Context, tenantID string, locator AttachmentObjectLocator) error {
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return err
	}
	switch strings.ToLower(locator.Driver) {
	case "local":
		if _, err := resolveLocalAttachmentDownloadPathForDelete(locator.Path, locator.LocalRoot, tenantID); err != nil {
			return err
		}
		return deleteLocalAttachmentObject(locator.Path, locator.LocalRoot)
	case "s3", "minio":
		if err := ensureTenantObjectKey(locator.Path, tenantID); err != nil {
			return err
		}
		creds, err := resolveStorageCredentials(ctx, locator)
		if err != nil {
			return err
		}
		return executeS3Delete(ctx, locator.Endpoint, locator.Bucket, locator.Region, locator.Path, creds)
	case "oss":
		if err := ensureTenantObjectKey(locator.Path, tenantID); err != nil {
			return err
		}
		creds, err := resolveStorageCredentials(ctx, locator)
		if err != nil {
			return err
		}
		return executeOssDelete(ctx, locator.Endpoint, locator.Bucket, locator.Path, creds.AccessKey, creds.SecretKey)
	default:
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func resolveLocalAttachmentDownloadPathForDelete(path, uploadRoot, tenantID string) (string, error) {
	if err := validateAttachmentTenantSegment(tenantID); err != nil {
		return "", err
	}
	rootPath, err := canonicalAttachmentPath(uploadRoot)
	if err != nil {
		return "", err
	}
	tenantRoot, err := canonicalAttachmentPath(filepath.Join(rootPath, tenantID))
	if err != nil {
		return "", err
	}
	if err := ensureAttachmentPathInsideRoot(tenantRoot, rootPath); err != nil {
		return "", err
	}
	targetPath, err := canonicalAttachmentPath(path)
	if err != nil {
		return "", err
	}
	if err := ensureAttachmentPathInsideRoot(targetPath, tenantRoot); err != nil {
		return "", err
	}
	return targetPath, nil
}

func AttachmentOutboundHTTPClient(ctx context.Context) (*http.Client, error) {
	policy, err := outboundhttp.NewPolicy(
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateOrigins").Strings(),
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateCidrs").Strings(),
	)
	if err != nil {
		return nil, err
	}
	timeoutSeconds := g.Cfg().MustGet(ctx, "security.outboundHttp.timeoutSeconds", 30).Int64()
	if timeoutSeconds <= 0 || timeoutSeconds > 120 {
		timeoutSeconds = 30
	}
	// 对象存储要传完整个文件：响应头按配置的超时返回，整个传输允许持续到上传记录的有效期。
	return outboundhttp.NewTransferClient(policy, time.Duration(timeoutSeconds)*time.Second, attachmentProvisioningStaleAfter), nil
}
