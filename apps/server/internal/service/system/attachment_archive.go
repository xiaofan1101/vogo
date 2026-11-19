package system

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

const (
	attachmentArchiveMaxFiles = 50
	attachmentArchiveMaxBytes = int64(500 << 20)
	attachmentNameMaxLength   = 255
	// 每个打包下载都在临时盘完整生成 zip（最大 500 MB），限制同时进行的数量，避免并发请求写满临时盘。
	maxConcurrentAttachmentArchives = 4
)

var attachmentArchiveSlots = make(chan struct{}, maxConcurrentAttachmentArchives)

// acquireAttachmentArchiveSlot 占用一个打包名额；名额用完时直接提示稍后重试，不让请求排队占着连接。
func acquireAttachmentArchiveSlot() (func(), error) {
	select {
	case attachmentArchiveSlots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-attachmentArchiveSlots }) }, nil
	default:
		return nil, inputerror.Invalid("当前打包下载较多，请稍后重试")
	}
}

// Rename 修改文件名（下载时使用的名称）；后缀必须不变，存储里的对象不动。
func (s *sAttachment) Rename(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if err := validateAttachmentName(name); err != nil {
		return err
	}
	tenantId := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := s.authorizeAttachmentTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		current, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).Fields("ext").LockUpdate().One()
		if err != nil {
			return err
		}
		if current.IsEmpty() {
			return inputerror.Invalid("文件不存在或已删除")
		}
		if !strings.EqualFold(strings.TrimPrefix(filepath.Ext(name), "."), strings.TrimPrefix(current["ext"].String(), ".")) {
			return inputerror.Invalid("文件后缀不能修改")
		}
		_, err = dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).
			Data(do.SysAttachment{Name: name, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return err
	})
}

func validateAttachmentName(name string) error {
	if name == "" || name == "." || name == ".." {
		return inputerror.Invalid("文件名不能为空")
	}
	if len([]rune(name)) > attachmentNameMaxLength {
		return inputerror.Invalid("文件名最长 255 个字符")
	}
	if strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return inputerror.Invalid("文件名不能包含目录分隔符或控制字符")
	}
	return nil
}

// DownloadArchive 把选中的文件打成 zip 写出。先检查每个文件的数据范围、数量与总大小，
// 再在临时文件里完整打包；全部文件读取成功后才调用 open（调用方此时写响应头）输出，
// 中途读不到文件时整个下载失败，不会发出残缺的 zip。
func (s *sAttachment) DownloadArchive(ctx context.Context, ids []int64, open func(size int64) io.Writer) error {
	if len(ids) > attachmentArchiveMaxFiles {
		return inputerror.Invalid(fmt.Sprintf("一次最多打包下载 %d 个文件", attachmentArchiveMaxFiles))
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantID(ctx)
	targets := make([]attachmentSignTarget, 0, len(ids))
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var total int64
		for _, id := range ids {
			target, err := s.loadAuthorizedAttachmentSignTargetTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			total += target.Size
			targets = append(targets, target)
		}
		if total > attachmentArchiveMaxBytes {
			return inputerror.Invalid("打包文件总大小不能超过 500 MB")
		}
		return nil
	})
	if err != nil {
		return err
	}
	release, err := acquireAttachmentArchiveSlot()
	if err != nil {
		return err
	}
	defer release()
	archive, err := os.CreateTemp("", "vogo-archive-*.zip")
	if err != nil {
		return err
	}
	defer func() {
		_ = archive.Close()
		_ = os.Remove(archive.Name())
	}()
	if err := writeAttachmentArchive(archive, targets, func(target attachmentSignTarget) (io.ReadCloser, error) {
		stream, err := s.openAttachmentTarget(ctx, tenantId, target)
		if err != nil {
			return nil, err
		}
		return stream.Reader, nil
	}); err != nil {
		return err
	}
	size, err := archive.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = io.Copy(open(size), archive)
	return err
}

func writeAttachmentArchive(w io.Writer, targets []attachmentSignTarget, open func(attachmentSignTarget) (io.ReadCloser, error)) error {
	archive := zip.NewWriter(w)
	used := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if err := writeAttachmentArchiveEntry(archive, uniqueArchiveName(used, target.Name), target, open); err != nil {
			return err
		}
	}
	return archive.Close()
}

func writeAttachmentArchiveEntry(archive *zip.Writer, name string, target attachmentSignTarget, open func(attachmentSignTarget) (io.ReadCloser, error)) error {
	reader, err := open(target)
	if err != nil {
		return err
	}
	defer reader.Close()
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
	if err != nil {
		return err
	}
	written, err := io.Copy(entry, io.LimitReader(reader, target.Size+1))
	if err != nil {
		return err
	}
	if written != target.Size {
		return fmt.Errorf("附件 %d 的内容与登记大小不一致", target.ID)
	}
	return nil
}

// uniqueArchiveName 去掉名称里的目录，同名文件依次追加「 (2)」「 (3)」。
func uniqueArchiveName(used map[string]struct{}, name string) string {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	if base == "." || base == "/" || base == ".." {
		base = "file"
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	candidate := base
	for count := 2; ; count++ {
		if _, taken := used[strings.ToLower(candidate)]; !taken {
			used[strings.ToLower(candidate)] = struct{}{}
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, count, ext)
	}
}
