package attachment

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 删除队列行里的对象定位快照损坏（解不开），或者和这一行记的存储驱动、路径对不上时，不能按它去删对象（可能删错文件），
// 这一行直接标成失败、记下原因，不再被领取；领取结果是「找到了但没领到」，任务接着处理后面的行。防的是坏行每次都被
// 领到又失败，堵住整个租户的删除队列，或者按对不上的定位删掉别的文件。
func TestCorruptDeleteQueueLocatorsAreMarkedFailedPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	root := t.TempDir()
	locator, err := EncodeAttachmentObjectLocator(AttachmentObjectLocator{Driver: "local", Path: filepath.Join(root, tenantID, "a.txt"), LocalRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	corrupt, mismatched := snowflake.GenID(), snowflake.GenID()
	for _, row := range []struct {
		id         int64
		path, url  string
		ageSeconds int
	}{
		{corrupt, filepath.Join(root, tenantID, "corrupt.txt"), "not-json", 120},
		{mismatched, filepath.Join(root, tenantID, "other.txt"), locator, 60},
	} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, created_at)
			VALUES ($1, $2, $3, 'local', $4, $5, 'pending', NOW() - make_interval(secs => $6))`, row.id, tenantID, snowflake.GenID(), row.path, row.url, row.ageSeconds); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int64{corrupt, mismatched} {
		item, found, claimed, err := Attachment().ClaimAttachmentDeleteQueueItem(ctx, tenantID)
		if err != nil || !found || claimed {
			t.Fatalf("claiming the row with a bad locator: item=%+v found=%v claimed=%v err=%v, want found but not claimed", item, found, claimed, err)
		}
		row, err := g.DB().GetOne(ctx, "SELECT status, error, processed_at FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND id=$2", tenantID, want)
		if err != nil {
			t.Fatal(err)
		}
		if row["status"].String() != "failed" || row["error"].String() == "" || row["processed_at"].IsEmpty() {
			t.Fatalf("queue row %d = %v, want failed with a reason", want, row.Map())
		}
	}
	if _, found, claimed, err := Attachment().ClaimAttachmentDeleteQueueItem(ctx, tenantID); err != nil || found || claimed {
		t.Fatalf("failed rows must not be claimed again: found=%v claimed=%v err=%v", found, claimed, err)
	}
}
