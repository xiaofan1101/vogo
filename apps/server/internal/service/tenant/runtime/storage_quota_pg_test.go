package runtime

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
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
	usage, err := Service().getQuotaUsage(ctx, tenantID, "max_storage")
	if err != nil {
		t.Fatal(err)
	}
	if usage != 6 {
		t.Fatalf("storage usage = %d MB, want 6 MB including the recycle bin", usage)
	}
	stats, err := Service().Stats(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.StorageUsage != 6 {
		t.Fatalf("tenant statistics storage = %d MB, want 6 MB including the recycle bin", stats.StorageUsage)
	}
}
