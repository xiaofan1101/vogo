package system

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func insertTestAttachment(ctx context.Context, tx gdb.TX, createdBy int64, name, ext string) (int64, error) {
	id := utility.GenID()
	_, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{
		Id: id, TenantId: consts.DefaultTenantId, Name: name, Url: "", Size: 10, Ext: ext,
		MimeType: "image/png", Driver: "local", Path: "/nonexistent/" + name, CreatedBy: createdBy,
	}).Insert()
	return id, err
}

func TestAttachmentListNormalizesExtensionAndShowsUploaderPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("list-check-%d.png", utility.GenID())
		id, err := insertTestAttachment(ctx, tx, f.Actor, name, "png")
		if err != nil {
			return err
		}
		out, err := Attachment().List(ctx, &model.AttachmentListInput{Page: 1, PageSize: 20, Name: name, Ext: " .PNG "})
		if err != nil {
			return err
		}
		if len(out.Items) != 1 || out.Items[0].Id != id || out.Items[0].CreatedByName != "删除回归用户" {
			t.Fatalf("extension filter must ignore the dot and case and show the uploader, got %+v", out.Items)
		}
		return nil
	})
}

func TestAttachmentReferencesListBusinessUsagePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		used, err := insertTestAttachment(ctx, tx, f.Actor, "used.png", "png")
		if err != nil {
			return err
		}
		unused, err := insertTestAttachment(ctx, tx, f.Actor, "unused.png", "png")
		if err != nil {
			return err
		}
		taskId := utility.GenID()
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: taskId, TenantId: consts.DefaultTenantId, ExportType: "user", AttachmentId: used, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		refs, err := Attachment().References(ctx, used)
		if err != nil {
			return err
		}
		if len(refs) != 1 || refs[0].Table != "sys_export_task" || refs[0].Count != 1 || len(refs[0].RecordIds) != 1 || refs[0].RecordIds[0] != taskId {
			t.Fatalf("export task reference must be listed, got %+v", refs)
		}
		if refs, err = Attachment().References(ctx, unused); err != nil || len(refs) != 0 {
			t.Fatalf("an unused file has no references, got %+v %v", refs, err)
		}
		return nil
	})
}

// 文件多了以后要能按上传人、上传时间找文件；平台还要看出文件存在哪套存储里。
func TestAttachmentListFiltersByUploaderAndTimeAndShowsStoragePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("filter-%d", utility.GenID())
		mine, err := insertTestAttachment(ctx, tx, f.Actor, prefix+"-mine.png", "png")
		if err != nil {
			return err
		}
		old, err := insertTestAttachment(ctx, tx, f.User, prefix+"-old.png", "png")
		if err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: mine}).Data(do.SysAttachment{StorageConfigId: 1}).Update(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE sys_attachment SET created_at=NOW()-INTERVAL '10 days' WHERE id=$1", old); err != nil {
			return err
		}
		byUploader, err := Attachment().List(ctx, &model.AttachmentListInput{Page: 1, PageSize: 20, Name: prefix, Uploader: f.Username + "_actor"})
		if err != nil {
			return err
		}
		if len(byUploader.Items) != 1 || byUploader.Items[0].Id != mine {
			return fmt.Errorf("uploader filter must keep only that user's files, got %+v", byUploader.Items)
		}
		recent, err := Attachment().List(ctx, &model.AttachmentListInput{Page: 1, PageSize: 20, Name: prefix, CreatedFrom: time.Now().AddDate(0, 0, -3).Format(time.RFC3339)})
		if err != nil {
			return err
		}
		if len(recent.Items) != 1 || recent.Items[0].Id != mine {
			return fmt.Errorf("upload time filter must drop older files, got %+v", recent.Items)
		}
		if recent.Items[0].StorageConfigName != "本地存储" {
			return fmt.Errorf("the platform sees which storage config holds the file, got %q", recent.Items[0].StorageConfigName)
		}
		return nil
	})
}
