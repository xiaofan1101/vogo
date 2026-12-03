package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 会员注销后清理头像：没有引用的附件直接申请永久删除，不进回收站；仍被其他会员引用的附件保持不动。
func TestPurgeUnreferencedAttachmentSkipsReferencedFilesPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("purge-%d", utility.GenID())
		free, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-free.csv", false)
		if err != nil {
			return err
		}
		shared, err := insertStoredCSVAttachment(ctx, tx, f.Actor, root, prefix+"-shared.csv", false)
		if err != nil {
			return err
		}
		memberID := utility.GenID()
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: fmt.Sprintf("p%09d", memberID%1_000_000_000),
			Username: prefix + "-member", Status: consts.StatusEnabled, LocalLoginEnabled: false, AvatarAttachmentId: shared}).Insert(); err != nil {
			return err
		}
		if err := Attachment().PurgeUnreferencedForTenant(ctx, consts.DefaultTenantId, shared); err == nil {
			return fmt.Errorf("an attachment still used as another member's avatar must not be purged")
		}
		if live, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: shared}).Count(); err != nil || live != 1 {
			return fmt.Errorf("the referenced attachment must stay, count=%d err=%v", live, err)
		}
		if err := Attachment().PurgeUnreferencedForTenant(ctx, consts.DefaultTenantId, free); err != nil {
			return fmt.Errorf("an unreferenced attachment must be purged: %w", err)
		}
		if live, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: free}).Count(); err != nil || live != 0 {
			return fmt.Errorf("the purged attachment must leave file management, count=%d err=%v", live, err)
		}
		systemDeleted, err := IsSystemDeletedAttachmentTx(ctx, tx, consts.DefaultTenantId, free)
		if err != nil || !systemDeleted {
			return fmt.Errorf("the purged attachment must not go to the recycle bin (%v)", err)
		}
		queued, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId, AttachmentId: free, PurgeRequested: true, Status: attachmentQueueStatusPending}).Count()
		if err != nil || queued != 1 {
			return fmt.Errorf("the stored object must be queued for deletion, count=%d err=%v", queued, err)
		}
		if err := Attachment().PurgeUnreferencedForTenant(ctx, consts.DefaultTenantId, free); err == nil {
			return fmt.Errorf("purging a removed attachment again must report that it is gone")
		}
		return nil
	})
}
