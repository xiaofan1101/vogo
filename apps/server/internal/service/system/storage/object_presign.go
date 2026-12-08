package storage

import (
	"context"
	"io"
	"mime"

	"vogo/internal/library/objectstore"
	systemattachment "vogo/internal/service/system/attachment"
)

// 备份、数据导出这类私有文件按备份存放位置（一套存储配置）读写；请求经对象存储 SDK 发出。

func (t BackupStorageTarget) open(ctx context.Context) (objectstore.Store, error) {
	creds, err := systemattachment.CredentialsForStorage(t.config)
	if err != nil {
		return nil, err
	}
	return systemattachment.OpenObjectStoreWith(ctx, objectstore.Config{Driver: t.Driver, Endpoint: t.Endpoint, Bucket: t.Bucket, Region: t.Region}, creds)
}

// PresignDownload 生成私有文件的限时下载地址：有效期按附件下载的规则收敛（默认 300 秒，最长 3600 秒），要求存储按附件下载、
// 用 fileName 作为文件名，内容类型固定为 application/octet-stream：浏览器直接打开这个地址时只会下载，不会显示或执行文件内容。
func (t BackupStorageTarget) PresignDownload(ctx context.Context, key, fileName string, expires int64) (string, error) {
	store, err := t.open(ctx)
	if err != nil {
		return "", err
	}
	return systemattachment.PresignObjectDownload(ctx, store, key, expires, objectstore.PresignOptions{
		ContentDisposition: mime.FormatMediaType(systemattachment.AttachmentDispositionDownload, map[string]string{"filename": fileName}),
		ContentType:        systemattachment.AttachmentDownloadContentType,
	})
}

// Put 一次写入私有文件。
func (t BackupStorageTarget) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	store, err := t.open(ctx)
	if err != nil {
		return err
	}
	return systemattachment.ObjectStorageError("storage.object_upload_rejected", store.Put(ctx, key, body, size, contentType))
}

// Delete 删除私有文件；对象已不存在视为删除成功。
func (t BackupStorageTarget) Delete(ctx context.Context, key string) error {
	store, err := t.open(ctx)
	if err != nil {
		return err
	}
	return systemattachment.ObjectStorageError("storage.object_delete_rejected", store.Delete(ctx, key))
}
