package attachment

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 重命名只改下载时使用的文件名，后缀必须不变，名称里不能带目录。
func TestAttachmentRenameKeepsTheExtensionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, fmt.Sprintf("rename-%d.png", snowflake.GenID()), "png")
		if err != nil {
			return err
		}
		if err := Attachment().Rename(ctx, id, "  季度报告.PNG "); err != nil {
			return err
		}
		name, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: id}).Fields("name").Value()
		if err != nil || name.String() != "季度报告.PNG" {
			return fmt.Errorf("the new name must be saved trimmed, got %v %v", name, err)
		}
		for _, invalid := range []string{"", "report.jpg", "report", "dir/report.png", `dir\report.png`, "..png\x00"} {
			if err := Attachment().Rename(ctx, id, invalid); err == nil {
				return fmt.Errorf("name %q must be rejected", invalid)
			}
		}
		return nil
	})
}

// insertStoredTestAttachment 在本地临时目录写入文件并登记附件，可以真正打开读取。
func insertStoredTestAttachment(ctx context.Context, tx gdb.TX, createdBy int64, root, name, content string) (int64, error) {
	id := snowflake.GenID()
	path := filepath.Join(root, consts.DefaultTenantId, fmt.Sprintf("%d-%s", id, name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return 0, err
	}
	locator, err := EncodeAttachmentObjectLocator(AttachmentObjectLocator{Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		return 0, err
	}
	if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{
		Id: id, TenantId: consts.DefaultTenantId, Name: name, Url: "", Size: len(content), Ext: strings.TrimPrefix(filepath.Ext(name), "."),
		MimeType: "text/plain", Driver: "local", Path: path, CreatedBy: createdBy,
	}).Insert(); err != nil {
		return 0, err
	}
	_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
		Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, AttachmentId: id, Driver: "local", Path: path, Url: locator, Status: AttachmentQueueStatusDone,
	}).Insert()
	return id, err
}

// 打包下载在写出任何内容前检查数量与总大小，通过后把每个文件写进 zip。
func TestAttachmentArchiveLimitsPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		first, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "notes.txt", "hello")
		if err != nil {
			return err
		}
		second, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "notes.txt", "world!")
		if err != nil {
			return err
		}
		var buffer bytes.Buffer
		if err := Attachment().DownloadArchive(ctx, []int64{first, second}, func(int64, time.Time) (io.Writer, error) { return &buffer, nil }); err != nil {
			return err
		}
		archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
		if err != nil || len(archive.File) != 2 || archive.File[0].Name == archive.File[1].Name {
			return fmt.Errorf("both files must be packed under distinct names, got %v", err)
		}

		id, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "big.bin", "x")
		if err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: id}).Data(do.SysAttachment{Size: attachmentArchiveMaxBytes + 1}).Update(); err != nil {
			return err
		}
		opened := false
		err = Attachment().DownloadArchive(ctx, []int64{id}, func(int64, time.Time) (io.Writer, error) { opened = true; return io.Discard, nil })
		if err == nil || opened {
			return fmt.Errorf("an archive over the size limit must be refused before writing, got %v opened=%v", err, opened)
		}
		tooMany := make([]int64, attachmentArchiveMaxFiles+1)
		for index := range tooMany {
			tooMany[index] = int64(index + 1)
		}
		if err := Attachment().DownloadArchive(ctx, tooMany, func(int64, time.Time) (io.Writer, error) { return io.Discard, nil }); err == nil {
			return fmt.Errorf("too many files must be refused")
		}
		return nil
	})
}

// 打包过程中有文件读不到时整个下载失败，不能先发出一个残缺的 zip。
func TestAttachmentArchiveFailsBeforeSendingWhenAFileIsMissingPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		present, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "present.txt", "hello")
		if err != nil {
			return err
		}
		missing, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "missing.txt", "gone")
		if err != nil {
			return err
		}
		path, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: missing}).Fields("path").Value()
		if err != nil {
			return err
		}
		if err := os.Remove(path.String()); err != nil {
			return err
		}
		opened := false
		err = Attachment().DownloadArchive(ctx, []int64{present, missing}, func(int64, time.Time) (io.Writer, error) { opened = true; return io.Discard, nil })
		if err == nil || opened {
			return fmt.Errorf("a missing file must fail the download before anything is sent, got err=%v opened=%v", err, opened)
		}
		return nil
	})
}

// 平台上传的合同、发票附件挂在客户租户的合同或发票上，平台删除前也要查到这些引用。
func TestPlatformAttachmentsUsedByTenantContractsCannotBeDeletedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "contract.pdf", "pdf")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant_contract (id, tenant_id, order_id, name, attachment_id) VALUES ($1, 'customer_tenant', 'order-1', '服务合同', $2)`,
			fmt.Sprintf("c%d", snowflake.GenID()), id); err != nil {
			return err
		}
		if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err == nil || !strings.Contains(err.Error(), "合同") {
			return fmt.Errorf("a contract of a customer tenant must block deleting the platform file, got %v", err)
		}
		return nil
	})
}

// 系统清理过期导出文件时直接申请永久删除：对象删除后元数据随之清除，不在回收站留下无法恢复的记录。
func TestGeneratedFilesArePurgedNotLeftInTheRecycleBinPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "export.csv", "a,b")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sys_attachment_delete_queue SET queued_at=NOW()-INTERVAL '10 days' WHERE attachment_id=$1`, id); err != nil {
			return err
		}
		if err := Attachment().DeleteGeneratedForTenant(ctx, consts.DefaultTenantId, []int64{id}); err != nil {
			return err
		}
		row, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{AttachmentId: id}).
			Fields("status, purge_requested, queued_at").One()
		if err != nil {
			return err
		}
		if row["status"].String() != "pending" || !row["purge_requested"].Bool() {
			return fmt.Errorf("the generated file must be queued for permanent deletion, got %v", row.Map())
		}
		if time.Since(row["queued_at"].GTime().Time) > time.Minute {
			return fmt.Errorf("the queue wait must count from this cleanup, got %v", row["queued_at"])
		}
		return nil
	})
}

// 重命名已删除或不存在的文件时提示文件不存在，不能假装成功。
func TestRenamingAMissingFileIsReportedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:attachment:rename"}); err != nil {
			return err
		}
		if err := Attachment().Rename(ctx, snowflake.GenID(), "report"); err == nil || !strings.Contains(err.Error(), "不存在") {
			return fmt.Errorf("renaming a missing file must be reported, got %v", err)
		}
		return nil
	})
}
