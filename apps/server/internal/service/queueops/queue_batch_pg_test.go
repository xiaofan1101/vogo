package queueops

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func insertAttachmentQueueItem(t *testing.T, tenantID string, attachmentID int64, status, errorText string) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(),
		`INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, error) VALUES ($1, $2, $3, 'local', 'p', 'u', $4, $5)`,
		id, tenantID, attachmentID, status, errorText); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment_delete_queue WHERE id=$1", id)
	})
	return id
}

func attachmentQueueStatus(t *testing.T, id int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.sys_attachment_delete_queue WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

// 队列明细按对象编号或名称查找；错误信息展示时会去掉凭据和链接参数，不能拿原文搜索以免逐字试探。
func TestQueueListFiltersByKeywordPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	insertAttachmentQueueItem(t, tenantID, 111, "failed", "connection refused")
	insertAttachmentQueueItem(t, tenantID, 222, "failed", "disk full")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	for keyword, want := range map[string]int{"222": 1, "disk": 0, "": 2, "nothing": 0} {
		list, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueAttachment, Page: 1, PageSize: 10, Keyword: keyword})
		if err != nil {
			t.Fatal(err)
		}
		if list.Total != want {
			t.Fatalf("keyword %q must match %d items, got %d", keyword, want, list.Total)
		}
	}
}

// 批量重试要么全部重新排队，要么在有项目状态已变化时全部不动。
func TestQueueBatchRetryIsAllOrNothingPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	first := insertAttachmentQueueItem(t, tenantID, 1, "failed", "x")
	second := insertAttachmentQueueItem(t, tenantID, 2, "failed", "y")
	third := insertAttachmentQueueItem(t, tenantID, 3, "failed", "z")
	finished := insertAttachmentQueueItem(t, tenantID, 4, "done", "")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	if err := QueueOps().Retry(ctx, QueueAttachment, []int64{first, second}, 1); err != nil {
		t.Fatal(err)
	}
	if attachmentQueueStatus(t, first) != "pending" || attachmentQueueStatus(t, second) != "pending" {
		t.Fatal("every selected failed item must be queued again")
	}
	if err := QueueOps().Retry(ctx, QueueAttachment, []int64{third, finished}, 1); err == nil {
		t.Fatal("a selection with an item that is no longer failed must be rejected")
	}
	if attachmentQueueStatus(t, third) != "failed" {
		t.Fatal("a rejected batch must not retry any item")
	}
}

// 重试后上一次的处理时间要清空，列表的「更新时间」不能还显示失败那次。
func TestQueueRetryClearsTheLastProcessedTimePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	id := insertAttachmentQueueItem(t, tenantID, 9, "failed", "x")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET processed_at=NOW()-INTERVAL '1 day' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := QueueOps().Retry(ctx, QueueAttachment, []int64{id}, 1); err != nil {
		t.Fatal(err)
	}
	processed, err := g.DB().GetValue(context.Background(), "SELECT processed_at FROM shared.sys_attachment_delete_queue WHERE id=$1", id)
	if err != nil || !processed.IsNil() {
		t.Fatalf("retrying must clear the last processed time, got %v %v", processed, err)
	}
}
