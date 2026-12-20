package attachment

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/utility/batchids"
	"vogo/utility/tenantslots"
)

const (
	attachmentArchiveMaxFiles = 50
	attachmentArchiveMaxBytes = int64(500 << 20)
	attachmentNameMaxLength   = 255
	// 每个打包下载都在临时盘完整生成 zip（最大 500 MB），限制同时进行的数量，避免并发请求写满临时盘。
	maxConcurrentAttachmentArchives = 4
	// 每个租户同时最多占用的打包名额，一个租户占不满全站名额。
	maxTenantAttachmentArchives = 2
	// 一个打包下载从占用名额起最多持续的时间（打包加写出）。500 MB 在 10 分钟内写完约需 0.85 MB/s；
	// 到点后读取存储和写出响应都会失败并释放名额，慢速读取的客户端不能一直占着全站名额。
	attachmentArchiveTimeLimit = 10 * time.Minute
)

// attachmentArchiveSlots 记录正在进行的打包下载：全站、每个租户都有上限，每个账号最多占一个名额。
var attachmentArchiveSlots = tenantslots.New(maxConcurrentAttachmentArchives, maxTenantAttachmentArchives)

// acquireAttachmentArchiveSlot 为租户里的账号占用一个打包名额；账号已有打包下载、本租户或全站名额用完时直接提示，
// 不让请求排队占着连接。
func acquireAttachmentArchiveSlot(tenantId string, userId int64) (func(), error) {
	release, err := attachmentArchiveSlots.Acquire(tenantId, attachmentArchiveOwner(tenantId, userId))
	switch {
	case errors.Is(err, tenantslots.ErrOwnerBusy):
		return nil, inputerror.Invalid("attachment.archive_in_progress")
	case errors.Is(err, tenantslots.ErrTenantBusy):
		return nil, inputerror.Invalid("attachment.archive_tenant_busy", i18n.Params{"count": maxTenantAttachmentArchives})
	case errors.Is(err, tenantslots.ErrGlobalBusy):
		return nil, inputerror.Invalid("attachment.archive_site_busy")
	case err != nil:
		return nil, err
	}
	return release, nil
}

func attachmentArchiveOwner(tenantId string, userId int64) string {
	return tenantId + ":" + strconv.FormatInt(userId, 10)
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
			return inputerror.Invalid("attachment.file_not_found")
		}
		if !strings.EqualFold(strings.TrimPrefix(filepath.Ext(name), "."), strings.TrimPrefix(current["ext"].String(), ".")) {
			return inputerror.Invalid("attachment.ext_locked")
		}
		_, err = dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: id}).
			Data(do.SysAttachment{Name: name, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return err
	})
}

func validateAttachmentName(name string) error {
	if name == "" || name == "." || name == ".." {
		return inputerror.Invalid("attachment.name_required")
	}
	if len([]rune(name)) > attachmentNameMaxLength {
		return inputerror.Invalid("attachment.name_too_long")
	}
	if strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return inputerror.Invalid("attachment.name_invalid_chars")
	}
	return nil
}

// DownloadArchive 把选中的文件打成 zip 写出。先检查每个文件的数据范围、数量与总大小，
// 再在临时文件里完整打包；全部文件读取成功后才调用 open（调用方此时按 deadline 设置写出截止时间、
// 写响应头）输出，中途读不到文件时整个下载失败，不会发出残缺的 zip。open 返回错误时不写出任何内容。
func (s *sAttachment) DownloadArchive(ctx context.Context, ids []int64, open func(size int64, deadline time.Time) (io.Writer, error)) error {
	if len(ids) > attachmentArchiveMaxFiles {
		return inputerror.Invalid("attachment.archive_too_many_files", i18n.Params{"max": attachmentArchiveMaxFiles})
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantID(ctx)
	targets := make([]AttachmentSignTarget, 0, len(ids))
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
			return inputerror.Invalid("attachment.archive_too_large")
		}
		return nil
	})
	if err != nil {
		return err
	}
	release, err := acquireAttachmentArchiveSlot(tenantId, bizctx.UserID(ctx))
	if err != nil {
		return err
	}
	defer release()
	deadline := time.Now().Add(attachmentArchiveTimeLimit)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	tmpDir, err := datadir.Ensure(datadir.Tmp)
	if err != nil {
		return err
	}
	archive, err := os.CreateTemp(tmpDir, "archive-*.zip")
	if err != nil {
		return err
	}
	defer func() {
		_ = archive.Close()
		_ = os.Remove(archive.Name())
	}()
	if err := writeAttachmentArchive(archive, targets, func(target AttachmentSignTarget) (io.ReadCloser, error) {
		stream, err := s.OpenAttachmentTarget(ctx, tenantId, target)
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
	writer, err := open(size, deadline)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, archive)
	return err
}

func writeAttachmentArchive(w io.Writer, targets []AttachmentSignTarget, open func(AttachmentSignTarget) (io.ReadCloser, error)) error {
	archive := zip.NewWriter(w)
	used := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if err := writeAttachmentArchiveEntry(archive, uniqueArchiveName(used, target.Name), target, open); err != nil {
			return err
		}
	}
	return archive.Close()
}

func writeAttachmentArchiveEntry(archive *zip.Writer, name string, target AttachmentSignTarget, open func(AttachmentSignTarget) (io.ReadCloser, error)) error {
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
		return gerror.Newf("附件 %d 的内容与登记大小不一致", target.ID)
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
