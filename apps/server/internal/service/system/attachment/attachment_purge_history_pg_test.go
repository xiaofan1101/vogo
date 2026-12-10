package attachment

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 迁移存储后源存储里留着旧副本；永久删除时旧副本也要清理，不能因为删掉了定位记录而永久残留。附件记录删除后，
// 重新排队的旧副本记录清掉附件编号，不留下指向已删除附件的记录（孤儿巡检按历史引用报父记录物理不存在）。
func TestPurgeAlsoCleansObjectsLeftByStorageMigrationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		attachmentID := snowflake.GenID()
		if _, err := tx.Exec("INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, deleted_at) VALUES ($1, $2, 'a.bin', '/a.bin', 1, NOW())", attachmentID, tenant); err != nil {
			return err
		}
		snapshot := func(path string) (string, error) {
			return EncodeAttachmentObjectLocator(AttachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: "./storage/uploads"})
		}
		oldSnapshot, err := snapshot(tenant + "/old/a.bin")
		if err != nil {
			return err
		}
		newSnapshot, err := snapshot(tenant + "/new/a.bin")
		if err != nil {
			return err
		}
		oldRow, purgedRow := snowflake.GenID(), snowflake.GenID()
		for _, row := range []do.SysAttachmentDeleteQueue{
			{Id: oldRow, TenantId: tenant, AttachmentId: attachmentID, Driver: "local", Path: tenant + "/old/a.bin", Url: oldSnapshot, Status: AttachmentQueueStatusDone, PurgeRequested: false},
			{Id: purgedRow, TenantId: tenant, AttachmentId: attachmentID, Driver: "local", Path: tenant + "/new/a.bin", Url: newSnapshot, Status: AttachmentQueueStatusDone, PurgeRequested: true},
		} {
			if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		if err := finalizeAttachmentPurgeTx(ctx, tx, tenant, purgedRow); err != nil {
			return err
		}
		old, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenant, Id: oldRow}).Fields("status,purge_requested,attachment_id").One()
		if err != nil {
			return err
		}
		if old.IsEmpty() || old["status"].String() != attachmentQueueStatusPending || old["purge_requested"].Bool() || old["attachment_id"].Int64() != 0 {
			return fmt.Errorf("the copy left by the migration must be queued for cleanup, got %v", old.Map())
		}
		metadata, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenant, Id: attachmentID}).Count()
		if err != nil {
			return err
		}
		if metadata != 0 {
			return fmt.Errorf("the purged attachment metadata must be removed")
		}
		return nil
	})
}
