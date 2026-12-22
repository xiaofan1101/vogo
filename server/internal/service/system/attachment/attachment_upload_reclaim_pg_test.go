package attachment

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 上传太慢时，清理任务可能已把上传中的记录当作中断领走并删除对象；此时上传不能再登记指向已删除对象的附件。
// 上传中的记录不关联附件（附件还没登记）；登记成功时同一事务把记录标为完成并写上附件编号。
func TestUploadsReclaimedWhileInProgressAreNotRecordedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		storage, err := LoadStorageConfig(ctx, 1)
		if err != nil {
			return err
		}
		for status, wantRecorded := range map[string]bool{attachmentQueueStatusProcessing: false, attachmentQueueStatusProvisioning: true} {
			queueID, attachmentID := snowflake.GenID(), snowflake.GenID()
			if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: queueID, TenantId: consts.DefaultTenantId,
				AttachmentId: 0, Driver: "local", Path: "/upload/big.bin", Url: "u", Status: status}).Insert(); err != nil {
				return err
			}
			row := do.SysAttachment{Id: attachmentID, TenantId: consts.DefaultTenantId, Name: "big.bin", Url: "", Size: 1, Ext: "bin",
				Driver: "local", Path: "/upload/big.bin", CreatedBy: f.Actor, StorageConfigId: storage.Id}
			err := finalizeAttachmentUploadTx(ctx, tx, consts.DefaultTenantId, queueID, storage, row, 1)
			count, countErr := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: attachmentID}).Count()
			if countErr != nil {
				return countErr
			}
			if wantRecorded && (err != nil || count != 1) {
				return fmt.Errorf("an upload that still owns its record must be saved, got err=%v count=%d", err, count)
			}
			if !wantRecorded && (!errors.Is(err, errAttachmentUploadReclaimed) || count != 0) {
				return fmt.Errorf("an upload reclaimed by cleanup must not be recorded, got err=%v count=%d", err, count)
			}
			queue, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{Id: queueID}).Fields("status,attachment_id").One()
			if err != nil {
				return err
			}
			wantStatus, wantAttachment := status, int64(0)
			if wantRecorded {
				wantStatus, wantAttachment = AttachmentQueueStatusDone, attachmentID
			}
			if queue["status"].String() != wantStatus || queue["attachment_id"].Int64() != wantAttachment {
				return fmt.Errorf("upload record from %s: got %v, want status %s with attachment %d", status, queue.Map(), wantStatus, wantAttachment)
			}
		}
		return nil
	})
}

// 上传中的记录要等到最大文件（10 GB）在慢速网络下也能传完才视为中断。
func TestProvisioningWindowCoversLargeUploads(t *testing.T) {
	if attachmentProvisioningStaleAfter < 6*time.Hour {
		t.Fatalf("uploads still in progress must not be reclaimed so early, window is %v", attachmentProvisioningStaleAfter)
	}
}
