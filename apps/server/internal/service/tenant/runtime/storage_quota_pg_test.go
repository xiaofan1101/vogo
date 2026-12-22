package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 回收站里的文件仍占用存储，存储配额必须把它算进去，否则反复「上传、删除」可以无限占用空间。
func TestStorageQuotaCountsFilesInTheRecycleBinPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	for _, deleted := range []bool{false, true} {
		query := "INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size) VALUES ($1, $2, 'a.bin', '/a.bin', $3)"
		if deleted {
			query = "INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, deleted_at) VALUES ($1, $2, 'a.bin', '/a.bin', $3, NOW())"
		}
		if _, err := g.DB().Exec(ctx, query, snowflake.GenID(), tenantID, 3<<20); err != nil {
			t.Fatal(err)
		}
	}
	// 配额读附件用量（附件包在改附件的同一事务里维护）：两个文件、一个在回收站，大小都计入。
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_usage (tenant_id, storage_config_id, file_count, live_count, total_size)
		VALUES ($1, 0, 2, 1, $2)`, tenantID, 6<<20); err != nil {
		t.Fatal(err)
	}
	usage, err := New().getQuotaUsage(ctx, tenantID, "max_storage")
	if err != nil {
		t.Fatal(err)
	}
	if usage != 6 {
		t.Fatalf("storage usage = %d MB, want 6 MB including the recycle bin", usage)
	}
	stats, err := New().Stats(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.StorageUsage != 6 {
		t.Fatalf("tenant statistics storage = %d MB, want 6 MB including the recycle bin", stats.StorageUsage)
	}
}
