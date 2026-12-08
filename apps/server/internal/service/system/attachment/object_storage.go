package attachment

import (
	"context"
	"errors"
	"strings"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/safelog"
)

// 对象存储的业务调用：按存储配置用各厂商官方 SDK 建立客户端（见 objectstore 包），业务只调用读写、删除、签名下载
// 和分片上传，签名和请求格式由 SDK 负责。所有请求走附件统一的出站 HTTP 客户端。

// ObjectStorageHTTPClient 返回对象存储请求用的出站 HTTP 客户端（拦截内网地址、统一超时）；
// 测试替换成能连本机假对象存储的客户端。
var ObjectStorageHTTPClient = AttachmentOutboundHTTPClient

// storageCredentials 是存储配置里保存的 AccessKey 和 SecretKey；S3、MinIO 都为空时由 SDK 按默认凭证链取。
type storageCredentials struct {
	AccessKey string
	SecretKey string
}

// CredentialsForStorage 返回存储配置的凭据：OSS、COS、US3 必须填写；S3、MinIO 可以不填。
func CredentialsForStorage(config StorageConfig) (storageCredentials, error) {
	if objectstore.Rules(config.Driver).KeysRequired && (config.AccessKey == "" || config.SecretKey == "") {
		return storageCredentials{}, inputerror.New(consts.CodeParamMissing, "storage.credentials_incomplete", i18n.Params{"driver": strings.ToUpper(config.Driver)})
	}
	return storageCredentials{AccessKey: config.AccessKey, SecretKey: config.SecretKey}, nil
}

// ResolveStorageCredentials 按附件定位快照记录的存储配置取凭据。
func ResolveStorageCredentials(ctx context.Context, locator AttachmentObjectLocator) (storageCredentials, error) {
	id, ok := storageConfigIdFromRef(locator.CredentialRef)
	if !ok {
		return storageCredentials{}, inputerror.New(consts.CodeParamInvalid, "attachment.storage_config_invalid")
	}
	config, err := LoadStorageConfig(ctx, id)
	if err != nil {
		return storageCredentials{}, err
	}
	return CredentialsForStorage(config)
}

// OpenObjectStore 按存储配置当前的位置和凭据建立客户端（上传新文件、连通性测试、备份）。
func OpenObjectStore(ctx context.Context, config StorageConfig) (objectstore.Store, error) {
	creds, err := CredentialsForStorage(config)
	if err != nil {
		return nil, err
	}
	return OpenObjectStoreWith(ctx, objectstore.Config{
		Driver: config.Driver, Endpoint: config.Endpoint, Bucket: config.Bucket, Region: config.Region,
	}, creds)
}

// openLocatorObjectStore 按附件定位快照记录的位置（上传时的存储位置）和存储配置当前的凭据建立客户端。
func openLocatorObjectStore(ctx context.Context, locator AttachmentObjectLocator) (objectstore.Store, error) {
	creds, err := ResolveStorageCredentials(ctx, locator)
	if err != nil {
		return nil, err
	}
	return openLocatorObjectStoreWith(ctx, locator, creds)
}

func openLocatorObjectStoreWith(ctx context.Context, locator AttachmentObjectLocator, creds storageCredentials) (objectstore.Store, error) {
	return OpenObjectStoreWith(ctx, objectstore.Config{
		Driver: locator.Driver, Endpoint: locator.Endpoint, Bucket: locator.Bucket, Region: locator.Region,
	}, creds)
}

func OpenObjectStoreWith(ctx context.Context, config objectstore.Config, creds storageCredentials) (objectstore.Store, error) {
	if strings.TrimSpace(config.Endpoint) == "" || strings.TrimSpace(config.Bucket) == "" {
		return nil, inputerror.New(consts.CodeParamMissing, "storage.object_config_incomplete")
	}
	client, err := ObjectStorageHTTPClient(ctx)
	if err != nil {
		return nil, err
	}
	config.AccessKey, config.SecretKey = creds.AccessKey, creds.SecretKey
	store, err := objectstore.Open(ctx, config, client)
	if errors.Is(err, objectstore.ErrUnsupportedDriver) {
		return nil, inputerror.New(consts.CodeParamInvalid, "storage.driver_unknown")
	}
	return store, err
}

// PresignObjectDownload 生成限时下载地址：有效期按附件下载的规则收敛（默认 300 秒，最长 3600 秒）。
func PresignObjectDownload(ctx context.Context, store objectstore.Store, key string, expires int64, options objectstore.PresignOptions) (string, error) {
	return store.PresignGet(ctx, key, time.Duration(normalizeAttachmentSignExpires(expires))*time.Second, options)
}

// ObjectStorageError 把存储拒绝请求转成按编码创建的报错（key 区分上传、删除、分片等），HTTP 状态码和原因作为参数：
// 连通性测试把它作为原因返回给平台管理员，业务队列只取状态码。网络错误等其他错误原样返回。
func ObjectStorageError(key string, err error) error {
	var rejected *objectstore.ServiceError
	if !errors.As(err, &rejected) {
		return err
	}
	return inputerror.Internal(key, i18n.Params{"status": rejected.Status, "detail": StorageErrorDetail(rejected)})
}

// StorageErrorDetail 是存储给出的「错误码: 说明」，去掉凭据和地址的查询串、合并成一行并截断。说明里的单引号写成双引号：
// 脱敏规则把单引号里的内容当成可能的凭据隐藏，存储的说明常用单引号括起请求头名称。
func StorageErrorDetail(rejected *objectstore.ServiceError) string {
	return safelog.PublicText(strings.ReplaceAll(rejected.Detail(), "'", `"`), StorageProbeReasonMaxRunes)
}

// AttachmentObjectSize 按附件定位快照查对象存储里文件的大小，供回收站恢复前确认文件仍在；文件不存在时返回 objectstore.ErrNotFound。
func AttachmentObjectSize(ctx context.Context, locator AttachmentObjectLocator) (int64, error) {
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return 0, err
	}
	store, err := openLocatorObjectStore(ctx, locator)
	if err != nil {
		return 0, err
	}
	size, err := store.Head(ctx, locator.Path)
	if errors.Is(err, objectstore.ErrNotFound) {
		return 0, err
	}
	return size, ObjectStorageError("storage.object_head_rejected", err)
}
