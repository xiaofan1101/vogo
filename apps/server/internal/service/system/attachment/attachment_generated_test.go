package attachment

import (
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
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility/snowflake"
)

// insertStoredCSVAttachment 按上传流程登记一个已落盘的 CSV：记录由 newStoredAttachmentRow 生成，并写入定位快照。
// generated 为真时与 StoreGeneratedCSV 生成的导出文件相同，且还没关联到导出任务（导出任务提交前的窗口期）。
func insertStoredCSVAttachment(ctx context.Context, tx gdb.TX, createdBy int64, root, name string, generated bool) (int64, error) {
	content := "id,name\n1,a\n"
	id := snowflake.GenID()
	path := filepath.Join(root, consts.DefaultTenantId, fmt.Sprintf("%d-%s", id, name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return 0, err
	}
	locator, err := EncodeAttachmentObjectLocator(AttachmentObjectLocator{Version: AttachmentLocatorVersion, Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		return 0, err
	}
	object := &StoredAttachmentObject{Name: name, Size: int64(len(content)), Ext: "csv", MimeType: "text/csv; charset=utf-8", Driver: "local", Path: path}
	if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(newStoredAttachmentRow(consts.DefaultTenantId, id, createdBy, 0, object, generated)).Insert(); err != nil {
		return 0, err
	}
	_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
		Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, AttachmentId: id, Driver: "local", Path: path, Url: locator, Status: AttachmentQueueStatusDone,
	}).Insert()
	return id, err
}

// StoreGeneratedCSV 登记导出文件时就带上系统生成标识，普通上传不带。
func TestStoreGeneratedCSVMarksTheFileAsSystemGenerated(t *testing.T) {
	source := sourcecheck.Read(t, "attachment.go")
	if !strings.Contains(sourcecheck.MethodBody(t, source, "StoreGeneratedCSV"), "GeneratedByServer: true") {
		t.Fatal("generated CSV exports must be stored as server-generated files")
	}
	if !strings.Contains(sourcecheck.MethodBody(t, source, "storeAttachmentSource"), "newStoredAttachmentRow(tenantId, id, userId, storage.Id, object, source.GeneratedByServer)") {
		t.Fatal("the attachment row must be registered with its generated marker in the same insert")
	}
	object := &StoredAttachmentObject{Name: "users.csv", Size: 1, Ext: "csv", MimeType: "text/csv; charset=utf-8", Driver: "local", Path: "/tmp/users.csv"}
	if row := newStoredAttachmentRow("default", 1, 2, 3, object, true); row.DeletedBy != SystemAttachmentDeleterID {
		t.Fatalf("generated files must carry the system marker, got %v", row.DeletedBy)
	}
	if row := newStoredAttachmentRow("default", 1, 2, 3, object, false); row.DeletedBy != nil {
		t.Fatalf("uploaded files must not carry the system marker, got %v", row.DeletedBy)
	}
}

// 导出文件在登记附件和写入导出任务之间有一段窗口期；这段时间里文件管理也不能列出、签名、改名、打包、查看引用或删除它，
// 只有导出任务的下载（复核权限后内部读取）能拿到文件。
func TestGeneratedExportFileStaysOutOfFileManagementPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("generated-%d", snowflake.GenID())
		generated, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-users.csv", true)
		if err != nil {
			return err
		}
		uploaded, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-notes.csv", false)
		if err != nil {
			return err
		}
		tenantId := consts.DefaultTenantId

		if _, err := Attachment().loadAuthorizedAttachmentSignTargetTx(ctx, tx, tenantId, generated); err == nil {
			return fmt.Errorf("a generated export file must not be signed through file management before it is linked to its export task")
		}
		if _, err := Attachment().loadAuthorizedAttachmentSignTargetTx(ctx, tx, tenantId, uploaded); err != nil {
			return fmt.Errorf("an uploaded file stays signable: %w", err)
		}
		list, err := Attachment().List(ctx, &model.AttachmentListInput{Page: 1, PageSize: 20, Name: prefix})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != uploaded {
			return fmt.Errorf("the file list must hide generated export files, got total=%d items=%+v", list.Total, list.Items)
		}
		if err := Attachment().Rename(ctx, generated, prefix+"-renamed.csv"); err == nil {
			return fmt.Errorf("a generated export file must not be renamed")
		}
		opened := false
		if err := Attachment().DownloadArchive(ctx, []int64{generated}, func(int64, time.Time) (io.Writer, error) { opened = true; return io.Discard, nil }); err == nil || opened {
			return fmt.Errorf("a generated export file must not be packed into an archive, err=%v opened=%v", err, opened)
		}
		if _, err := Attachment().References(ctx, generated); err == nil {
			return fmt.Errorf("a generated export file must not be inspected through file management")
		}
		if err := Attachment().Delete(ctx, []int64{generated}); err == nil {
			return fmt.Errorf("a generated export file must not be deleted through file management")
		}
		live, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: generated}).Count()
		if err != nil || live != 1 {
			return fmt.Errorf("the generated export file must stay in place, count=%d err=%v", live, err)
		}
		// 导出任务下载在复核导出权限后按租户直接加载文件，不经过文件管理的授权。
		if target, err := Attachment().loadAttachmentSignTargetTx(ctx, tx, tenantId, generated); err != nil || target.ID != generated {
			return fmt.Errorf("the export task download must still load the generated file, got %+v %v", target, err)
		}
		return nil
	})
}
