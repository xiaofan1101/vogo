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

// PutMultipart 分片上传一个超过一次 PUT 上限的私有文件：从 body 按 partSize 依次切片上传，全部传完再合并；
// 任何一片失败都放弃这次分片上传，存储里不留残片。
func (t BackupStorageTarget) PutMultipart(ctx context.Context, key string, body io.ReaderAt, size int64, contentType string, partSize int64) error {
	store, err := t.open(ctx)
	if err != nil {
		return err
	}
	uploadID, err := store.CreateMultipart(ctx, key, contentType)
	if err != nil {
		return systemattachment.ObjectStorageError("storage.object_upload_rejected", err)
	}
	parts, err := uploadObjectParts(ctx, store, key, uploadID, body, size, partSize)
	if err == nil {
		err = store.CompleteMultipart(ctx, key, uploadID, parts)
	}
	if err != nil {
		// 放弃时用不受取消影响的上下文：上传被取消时也要清掉已传的片。
		_ = store.AbortMultipart(context.WithoutCancel(ctx), key, uploadID)
		return systemattachment.ObjectStorageError("storage.object_upload_rejected", err)
	}
	return nil
}

// uploadObjectParts 按 partSize 依次上传每一片，返回各片的编号和 ETag。
func uploadObjectParts(ctx context.Context, store objectstore.Store, key, uploadID string, body io.ReaderAt, size, partSize int64) ([]objectstore.Part, error) {
	parts := make([]objectstore.Part, 0, (size+partSize-1)/partSize)
	for offset, number := int64(0), 1; offset < size; offset, number = offset+partSize, number+1 {
		length := min(partSize, size-offset)
		etag, err := store.UploadPart(ctx, key, uploadID, number, io.NewSectionReader(body, offset, length), length)
		if err != nil {
			return nil, err
		}
		parts = append(parts, objectstore.Part{Number: number, ETag: etag})
	}
	return parts, nil
}

// Delete 删除私有文件；对象已不存在视为删除成功。
func (t BackupStorageTarget) Delete(ctx context.Context, key string) error {
	store, err := t.open(ctx)
	if err != nil {
		return err
	}
	return systemattachment.ObjectStorageError("storage.object_delete_rejected", store.Delete(ctx, key))
}
