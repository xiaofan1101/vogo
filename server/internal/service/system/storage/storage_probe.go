package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	systemattachment "vogo/internal/service/system/attachment"
)

// storageProbeDir 是连通性测试写入探测文件的目录，测试结束即删除探测文件。
const storageProbeDir = ".vogo-probe"

// probeStorage 写入并删除一个探测文件，确认存储目录或对象存储可写、可删。
func probeStorage(ctx context.Context, config systemattachment.StorageConfig) error {
	content := []byte("vogo storage probe")
	key := fmt.Sprintf("%s/%d-%d.txt", storageProbeDir, config.Id, time.Now().UnixNano())
	source := systemattachment.AttachmentUploadSource{
		Name: path.Base(key), Size: int64(len(content)), MimeType: "text/plain", GeneratedByServer: true,
		Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil },
	}
	if config.Driver == "local" {
		return probeLocalStorage(config, key, source)
	}
	driver, err := systemattachment.AttachmentDriverFor(config)
	if err != nil {
		return err
	}
	locator := systemattachment.AttachmentObjectLocator{
		Version: systemattachment.AttachmentLocatorVersion, Driver: config.Driver, Path: key, Endpoint: config.Endpoint,
		Bucket: config.Bucket, Region: config.Region, CredentialRef: systemattachment.StorageCredentialRef(config.Id),
	}
	object := &systemattachment.StoredAttachmentObject{Name: source.Name, Size: source.Size, MimeType: source.MimeType, Driver: config.Driver, Path: key}
	if err := driver.Save(ctx, object, locator, source); err != nil {
		return storageProbeError("storage.probe_write_failed", err)
	}
	if err := deleteProbeObject(ctx, config, locator.Path); err != nil {
		return storageProbeError("storage.probe_delete_failed", err)
	}
	return nil
}

// deleteProbeObject 用被测配置自己的凭据删除探测文件，修改默认配置时测试的是尚未保存的新凭据。
func deleteProbeObject(ctx context.Context, config systemattachment.StorageConfig, key string) error {
	store, err := systemattachment.OpenObjectStore(ctx, config)
	if err != nil {
		return err
	}
	return systemattachment.ObjectStorageError("storage.object_delete_rejected", store.Delete(ctx, key))
}

// storageConnectivityError 把探测失败整理成「连通性测试未通过：原因」。原因是能告诉调用方的报错时用它的编码和参数，
// 按请求语言翻译；内部错误只写服务端日志，提示改为「无法访问存储」。
func storageConnectivityError(ctx context.Context, err error) error {
	if !inputerror.IsClientErrorCode(gerror.Code(err).Code()) {
		g.Log().Warningf(ctx, "存储连通性测试失败 error=%s", safelog.DiagnosticError(err))
		return inputerror.Invalid("storage.connectivity_failed", i18n.Params{"reason": i18n.M("storage.unreachable")})
	}
	return inputerror.Invalid("storage.connectivity_failed", i18n.Params{"reason": safelog.PublicMessage(err, systemattachment.StorageProbeReasonMaxRunes)})
}

// storageProbeError 在失败的步骤（stepKey 是步骤的编码）后面附上原因：按编码创建的报错用它的编码和参数，按请求语言翻译；
// 系统、网络返回的原文不翻译，去掉凭据、合并成一行并截断，避免把长篇响应原样返回。
func storageProbeError(stepKey string, err error) error {
	return inputerror.Invalid("storage.probe_step_failed", i18n.Params{"step": i18n.M(stepKey), "reason": safelog.PublicMessage(err, systemattachment.StorageProbeReasonMaxRunes)})
}

func probeLocalStorage(config systemattachment.StorageConfig, key string, source systemattachment.AttachmentUploadSource) error {
	root, err := systemattachment.CanonicalAttachmentPath(config.LocalPath)
	if err != nil {
		return err
	}
	if filepath.Dir(root) == root {
		return inputerror.Invalid("storage.local_root_forbidden")
	}
	dir := filepath.Join(root, storageProbeDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return storageProbeError("storage.probe_directory_unavailable", err)
	}
	file := filepath.Join(root, filepath.FromSlash(key))
	if err := systemattachment.SaveAttachmentSource(source, file); err != nil {
		return storageProbeError("storage.probe_write_failed", err)
	}
	if err := os.Remove(file); err != nil {
		return storageProbeError("storage.probe_delete_failed", err)
	}
	// 探测目录为空时一并删除；目录里还有其他探测文件时保留。
	_ = os.Remove(dir)
	return nil
}
