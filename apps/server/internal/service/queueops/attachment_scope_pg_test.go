package queueops

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 永久删除申请针对的是上传人的文件：撤回、重试都要求附件在操作人的附件数据范围内（与附件列表同一规则），
// 列表只给能操作的项显示按钮；系统生成文件的到期清理不能撤回，列表也不能显示撤回按钮。
func TestAttachmentPurgeActionsFollowAttachmentDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		purge := func(createdBy, deletedBy int64, status string) (int64, error) {
			attachmentID, queueID := snowflake.GenID(), snowflake.GenID()
			if _, err := tx.Exec(`INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, created_by, deleted_at, deleted_by)
				VALUES ($1, $2, 'a.png', 'u', 1, $3, NOW(), $4)`, attachmentID, tenant, createdBy, deletedBy); err != nil {
				return 0, err
			}
			_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: queueID, TenantId: tenant, AttachmentId: attachmentID,
				Driver: "local", Path: "p", Url: "u", Status: status, PurgeRequested: true}).Insert()
			return queueID, err
		}
		othersPending, err := purge(f.User, f.User, "pending")
		if err != nil {
			return err
		}
		ownPending, err := purge(f.Actor, f.Actor, "pending")
		if err != nil {
			return err
		}
		othersFailed, err := purge(f.User, f.User, "failed")
		if err != nil {
			return err
		}
		ownFailed, err := purge(f.Actor, f.Actor, "failed")
		if err != nil {
			return err
		}
		// 系统清理到期导出时删除人记为 0。
		generated, err := purge(f.Actor, 0, "pending")
		if err != nil {
			return err
		}
		queueRow := func(id int64) (string, bool, error) {
			row, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenant, Id: id}).Fields("status,purge_requested,attachment_id").One()
			return row["status"].String(), row["purge_requested"].Bool(), err
		}
		listed := func(id int64) (model.QueueItem, error) {
			attachmentID, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenant, Id: id}).Fields("attachment_id").Value()
			if err != nil {
				return model.QueueItem{}, err
			}
			list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueAttachment, Page: 1, PageSize: 10, Keyword: strconv.FormatInt(attachmentID.Int64(), 10)})
			if err != nil {
				return model.QueueItem{}, err
			}
			if len(list.Items) != 1 {
				return model.QueueItem{}, fmt.Errorf("queue item %d must be listed once, got %+v", id, list.Items)
			}
			return list.Items[0], nil
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:queue:list", "system:queue:retry", "system:queue:cancel"}); err != nil {
			return err
		}
		for id, want := range map[int64][2]bool{
			othersPending: {false, false}, ownPending: {true, false}, generated: {false, false},
			othersFailed: {false, false}, ownFailed: {false, true},
		} {
			item, err := listed(id)
			if err != nil {
				return err
			}
			if item.CanCancel != want[0] || item.CanRetry != want[1] {
				return fmt.Errorf("queue item %d must offer cancel=%v retry=%v, got %+v", id, want[0], want[1], item)
			}
		}

		if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{othersPending}, false); err == nil {
			return fmt.Errorf("a purge outside the operator's attachment data scope must not be withdrawn")
		}
		if status, purgeRequested, err := queueRow(othersPending); err != nil || status != "pending" || !purgeRequested {
			return fmt.Errorf("a refused withdrawal must keep the purge pending, got %s %v %v", status, purgeRequested, err)
		}
		if err := QueueOps().Retry(ctx, QueueAttachment, []int64{othersFailed}, 1); err == nil {
			return fmt.Errorf("a purge outside the operator's attachment data scope must not be retried")
		}
		if status, _, err := queueRow(othersFailed); err != nil || status != "failed" {
			return fmt.Errorf("a refused retry must keep the item failed, got %s %v", status, err)
		}
		if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{generated}, false); err == nil {
			return fmt.Errorf("the purge of a system-generated file must not be withdrawn")
		}
		if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{ownPending}, false); err != nil {
			return fmt.Errorf("the operator may withdraw a purge of a file in scope, got %v", err)
		}
		if err := QueueOps().Retry(ctx, QueueAttachment, []int64{ownFailed}, 1); err != nil {
			return fmt.Errorf("the operator may retry a purge of a file in scope, got %v", err)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:queue:list", "system:queue:retry", "system:queue:cancel"}); err != nil {
			return err
		}
		if item, err := listed(othersPending); err != nil || !item.CanCancel {
			return fmt.Errorf("with all data the purge must be withdrawable, got %+v %v", item, err)
		}
		if err := QueueOps().Cancel(ctx, QueueAttachment, []int64{othersPending}, false); err != nil {
			return fmt.Errorf("with all data the purge may be withdrawn, got %v", err)
		}
		// 附件记录已不存在的失败项无法按上传人判断范围，全部数据范围仍然可以重试，不能永远卡在失败。
		missingFailed := snowflake.GenID()
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: missingFailed, TenantId: tenant, AttachmentId: snowflake.GenID(),
			Driver: "local", Path: "p", Url: "u", Status: "failed", PurgeRequested: true}).Insert(); err != nil {
			return err
		}
		if err := QueueOps().Retry(ctx, QueueAttachment, []int64{missingFailed}, 1); err != nil {
			return fmt.Errorf("with all data a failed purge whose attachment record is gone may be retried, got %v", err)
		}
		return nil
	})
}
