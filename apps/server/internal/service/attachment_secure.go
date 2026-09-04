package service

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
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/outboundhttp"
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
	attachmentQueueStatusDone           = "done"
	attachmentProvisioningStaleAfter    = 5 * time.Minute
	attachmentDeleteLeaseDuration       = 5 * time.Minute
)

type localAttachmentDownloadTokenPayload struct {
	Version      int    `json:"v"`
	TenantID     string `json:"tenantId"`
	AttachmentID int64  `json:"attachmentId"`
	ExpiresAt    int64  `json:"exp"`
}

type attachmentObjectLocator struct {
	Version       int    `json:"v"`
	Driver        string `json:"driver"`
	Path          string `json:"path"`
	LocalRoot     string `json:"localRoot,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
	Bucket        string `json:"bucket,omitempty"`
	Region        string `json:"region,omitempty"`
	CredentialRef string `json:"credentialRef,omitempty"`
}

func encodeLocalAttachmentDownloadToken(key []byte, tenantID string, attachmentID, expiresAt int64) (string, error) {
	if len(key) == 0 || validateAttachmentTenantSegment(tenantID) != nil || attachmentID <= 0 || expiresAt <= 0 {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件下载凭证参数无效")
	}
	payload, err := json.Marshal(localAttachmentDownloadTokenPayload{
		Version:      localAttachmentDownloadTokenVersion,
		TenantID:     tenantID,
		AttachmentID: attachmentID,
		ExpiresAt:    expiresAt,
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

func buildLocalAttachmentDownloadURL(ctx context.Context, tenantID string, attachmentID, expiresAt int64) (string, error) {
	key, err := utility.AttachmentDownloadSigningKey(ctx)
	if err != nil {
		return "", err
	}
	token, err := encodeLocalAttachmentDownloadToken(key, tenantID, attachmentID, expiresAt)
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
	err = Tenant().WithTenantContext(ctx, payload.TenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		target, err = s.loadLocalAttachmentDownloadTargetTx(ctx, tx, payload.TenantID, payload.AttachmentID)
		return err
	})
	if err != nil {
		return nil, err
	}
	path, err := resolveLocalAttachmentDownloadPath(target.Path, target.LocalRoot, payload.TenantID)
	if err != nil {
		return nil, attachmentDownloadDeniedError()
	}
	return &model.AttachmentDownloadOutput{Path: path}, nil
}

type localAttachmentDownloadTarget struct {
	Path      string
	LocalRoot string
}

func (s *sAttachment) loadLocalAttachmentDownloadTargetTx(ctx context.Context, tx gdb.TX, tenantID string, attachmentID int64) (localAttachmentDownloadTarget, error) {
	var attachment struct {
		ID     int64  `json:"id"`
		Driver string `json:"driver"`
		Path   string `json:"path"`
	}
	if err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Fields("id, driver, path").
		Where(do.SysAttachment{Id: attachmentID, TenantId: tenantID}).
		Scan(&attachment); err != nil && !isNoRowsError(err) {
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
		Scan(&queueItem); err != nil && !isNoRowsError(err) {
		return localAttachmentDownloadTarget{}, err
	}
	locator, err := attachmentLocatorFromSnapshotOrLegacyTx(ctx, tx, tenantID, queueItem.URL, attachment.Driver, attachment.Path)
	if err != nil {
		return localAttachmentDownloadTarget{}, attachmentDownloadDeniedError()
	}
	return localAttachmentDownloadTarget{Path: attachment.Path, LocalRoot: locator.LocalRoot}, nil
}

func localAttachmentRootFromLocator(rawLocator, attachmentPath string) (string, bool) {
	locator, err := decodeAttachmentObjectLocator(rawLocator)
	if err != nil || strings.ToLower(locator.Driver) != "local" || locator.Path != attachmentPath || strings.TrimSpace(locator.LocalRoot) == "" {
		return "", false
	}
	return locator.LocalRoot, true
}

func resolveLocalAttachmentDownloadPath(path, uploadRoot, tenantID string) (string, error) {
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

func encodeAttachmentObjectLocator(locator attachmentObjectLocator) (string, error) {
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

func decodeAttachmentObjectLocator(raw string) (attachmentObjectLocator, error) {
	if len(raw) == 0 || len(raw) > attachmentLocatorMaxBytes {
		return attachmentObjectLocator{}, gerror.New("附件存储定位快照无效")
	}
	var locator attachmentObjectLocator
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&locator); err != nil {
		return attachmentObjectLocator{}, err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return attachmentObjectLocator{}, gerror.New("附件存储定位快照无效")
	}
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return attachmentObjectLocator{}, err
	}
	return locator, nil
}

func validateAttachmentObjectLocator(locator attachmentObjectLocator) error {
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

func attachmentLocatorMatchesObject(locator attachmentObjectLocator, driver, path string) bool {
	return strings.EqualFold(strings.TrimSpace(locator.Driver), strings.TrimSpace(driver)) && locator.Path == path
}

func attachmentLocatorFromSnapshotOrLegacyTx(ctx context.Context, tx gdb.TX, tenantID, rawLocator, driver, path string) (attachmentObjectLocator, error) {
	trimmedLocator := strings.TrimSpace(rawLocator)
	if trimmedLocator != "" {
		locator, err := decodeAttachmentObjectLocator(trimmedLocator)
		if err == nil {
			if !attachmentLocatorMatchesObject(locator, driver, path) {
				return attachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件存储定位快照与元数据不一致")
			}
			return locator, nil
		}
		if strings.HasPrefix(trimmedLocator, "{") {
			return attachmentObjectLocator{}, gerror.Wrap(err, "附件存储定位快照损坏")
		}
	}
	return attachmentLocatorForLegacyQueueItemTx(ctx, tx, tenantID, driver, path)
}

func signAttachmentObjectLocator(ctx context.Context, tenantID string, locator attachmentObjectLocator, expires int64, now time.Time) (string, error) {
	switch strings.ToLower(strings.TrimSpace(locator.Driver)) {
	case "s3", "minio":
		creds, err := resolveS3CredentialsForTenantOutsideTransaction(ctx, tenantID, locator.Driver)
		if err != nil {
			return "", err
		}
		return buildAttachmentPresignedURLFromLocator(locator, creds, "", "", expires, now)
	case "oss":
		accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String())
		secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String())
		return buildAttachmentPresignedURLFromLocator(locator, s3Credentials{}, accessKey, secretKey, expires, now)
	default:
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件必须使用服务端短期下载凭证")
	}
}

func buildAttachmentPresignedURLFromLocator(locator attachmentObjectLocator, s3Creds s3Credentials, ossAccessKey, ossSecretKey string, expires int64, now time.Time) (string, error) {
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return "", err
	}
	switch strings.ToLower(strings.TrimSpace(locator.Driver)) {
	case "s3", "minio":
		return buildS3PresignedGetURLWithToken(locator.Endpoint, locator.Bucket, locator.Path, locator.Region, s3Creds.AccessKey, s3Creds.SecretKey, s3Creds.SessionToken, expires, now)
	case "oss":
		return buildOssPresignedGetURL(locator.Endpoint, locator.Bucket, locator.Path, ossAccessKey, ossSecretKey, expires, now)
	default:
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "本地附件必须使用服务端短期下载凭证")
	}
}

func resolveS3CredentialsForTenantOutsideTransaction(ctx context.Context, tenantID, driver string) (s3Credentials, error) {
	var configured s3Credentials
	if err := withAttachmentTenantTransaction(ctx, tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		accessKey, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "accessKey", "")
		if err != nil {
			return err
		}
		secretKey, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "secretKey", "")
		if err != nil {
			return err
		}
		sessionToken, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "sessionToken", "")
		if err != nil {
			return err
		}
		configured = s3Credentials{
			AccessKey:    strings.TrimSpace(accessKey),
			SecretKey:    strings.TrimSpace(secretKey),
			SessionToken: strings.TrimSpace(sessionToken),
		}
		return nil
	}); err != nil {
		return s3Credentials{}, err
	}
	return resolveS3CredentialsFallback(ctx, configured)
}

func withAttachmentTenantTransaction(ctx context.Context, tenantID string, propagation gdb.Propagation, fn func(context.Context, gdb.TX) error) error {
	scope, err := Tenant().getTenantScope(ctx, tenantID)
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func attachmentLocatorForLegacyQueueItemTx(ctx context.Context, tx gdb.TX, tenantID, driver, path string) (attachmentObjectLocator, error) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	locator := attachmentObjectLocator{Version: attachmentLocatorVersion, Driver: driver, Path: path}
	switch driver {
	case "", "local":
		locator.Driver = "local"
		root, err := attachmentConfigStringTx(ctx, tx, tenantID, "upload.localPath", "upload.localPath", "./resource/upload")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		locator.LocalRoot = strings.TrimSpace(root)
		return locator, validateAttachmentObjectLocator(locator)
	case "s3", "minio":
		endpoint, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "endpoint", "")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		bucket, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "bucket", "")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		region, err := uploadConfigStringTx(ctx, tx, tenantID, driver, "region", "us-east-1")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		locator.Endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
		locator.Bucket = strings.TrimSpace(bucket)
		locator.Region = strings.TrimSpace(region)
		locator.CredentialRef = "server-config:upload." + driver
		return locator, validateAttachmentObjectLocator(locator)
	case "oss":
		endpoint, err := uploadConfigStringTx(ctx, tx, tenantID, "oss", "endpoint", "")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		bucket, err := uploadConfigStringTx(ctx, tx, tenantID, "oss", "bucket", "")
		if err != nil {
			return attachmentObjectLocator{}, err
		}
		locator.Endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
		locator.Bucket = strings.TrimSpace(bucket)
		locator.CredentialRef = "server-config:upload.oss"
		return locator, validateAttachmentObjectLocator(locator)
	default:
		return attachmentObjectLocator{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func deleteAttachmentObjectByLocatorOutsideTransaction(ctx context.Context, tenantID string, locator attachmentObjectLocator) error {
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
		creds, err := resolveS3CredentialsForTenantOutsideTransaction(ctx, tenantID, locator.Driver)
		if err != nil {
			return err
		}
		return executeS3Delete(ctx, locator.Endpoint, locator.Bucket, locator.Region, locator.Path, creds)
	case "oss":
		accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String())
		secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String())
		if accessKey == "" || secretKey == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 删除凭证配置不完整")
		}
		return executeOssDelete(ctx, locator.Endpoint, locator.Bucket, locator.Path, accessKey, secretKey)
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

func attachmentOutboundHTTPClient(ctx context.Context) (*http.Client, error) {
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
	return outboundhttp.NewClient(policy, time.Duration(timeoutSeconds)*time.Second), nil
}
