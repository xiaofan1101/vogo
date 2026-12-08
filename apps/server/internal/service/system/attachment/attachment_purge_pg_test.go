package attachment

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 会员注销后清理头像：没有引用的附件软删除进回收站，文件保留，管理员可以恢复或永久删除；仍被其他会员引用的附件保持不动。
func TestSoftDeleteUnreferencedAttachmentKeepsTheFileInTheRecycleBinPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("purge-%d", snowflake.GenID())
		free, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-free.csv", false)
		if err != nil {
			return err
		}
		shared, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-shared.csv", false)
		if err != nil {
			return err
		}
		memberID := snowflake.GenID()
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: fmt.Sprintf("p%09d", memberID%1_000_000_000),
			Username: prefix + "-member", Status: consts.StatusEnabled, LocalLoginEnabled: false, AvatarAttachmentId: shared}).Insert(); err != nil {
			return err
		}
		if err := Attachment().SoftDeleteUnreferencedForTenant(ctx, consts.DefaultTenantId, shared); err == nil {
			return fmt.Errorf("an attachment still used as another member's avatar must not be deleted")
		}
		if live, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: shared}).Count(); err != nil || live != 1 {
			return fmt.Errorf("the referenced attachment must stay, count=%d err=%v", live, err)
		}
		if err := Attachment().SoftDeleteUnreferencedForTenant(ctx, consts.DefaultTenantId, free); err != nil {
			return fmt.Errorf("an unreferenced attachment must be soft-deleted: %w", err)
		}
		if live, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: free}).Count(); err != nil || live != 0 {
			return fmt.Errorf("the deleted attachment must leave file management, count=%d err=%v", live, err)
		}
		row, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{Id: free}).Fields("deleted_at IS NOT NULL AS deleted, deleted_by IS NULL AS no_deleter").One()
		if err != nil || !row["deleted"].Bool() || !row["no_deleter"].Bool() {
			return fmt.Errorf("the attachment row must stay soft-deleted without a deleter, got %v (%v)", row, err)
		}
		systemDeleted, err := IsSystemDeletedAttachmentTx(ctx, tx, consts.DefaultTenantId, free)
		if err != nil || systemDeleted {
			return fmt.Errorf("the deleted avatar must go to the recycle bin like other deleted files (%v)", err)
		}
		// 上传登记时就有一条清理定位记录（回收站永久删除要用）；软删除不申请永久删除。
		queued, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId, AttachmentId: free, PurgeRequested: true}).Count()
		if err != nil || queued != 0 {
			return fmt.Errorf("the stored object must be kept, not requested for permanent deletion, count=%d err=%v", queued, err)
		}
		if err := Attachment().SoftDeleteUnreferencedForTenant(ctx, consts.DefaultTenantId, free); err == nil {
			return fmt.Errorf("deleting a removed attachment again must report that it is gone")
		}
		return nil
	})
}
