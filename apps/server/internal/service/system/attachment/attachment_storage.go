package attachment

import (
	"context"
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
	"github.com/gogf/gf/v2/os/gfile"

	"vogo/internal/consts"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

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
