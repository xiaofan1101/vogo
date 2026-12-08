package attachment

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 文件数只算未删除的文件；占用空间含回收站里的文件，与存储配额的计算一致。
func TestAttachmentUsageCountsActiveFilesAndRecycledSpacePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	// 租户必须有套餐才能计算配额（套餐缺失按拒绝处理）；这个套餐不限存储。
	packageID := fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.tenant_package (id,name,code,status) VALUES ($1,$1,$1,1)", packageID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=$2 WHERE id=$1", tenantID, packageID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "UPDATE public.tenant SET package_id=NULL WHERE id=$1", tenantID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", packageID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_attachment WHERE tenant_id=$1", tenantID)
	})
	for _, row := range []struct {
		size    int64
		deleted bool
	}{{1024, false}, {2048, false}, {4096, true}} {
		deletedAt := "NULL"
		if row.deleted {
			deletedAt = "NOW()"
		}
		if _, err := g.DB().Exec(context.Background(),
			`INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, deleted_at) VALUES ($1, $2, 'usage.txt', 'local://usage', $3, `+deletedAt+`)`,
			snowflake.GenID(), tenantID, row.size); err != nil {
			t.Fatal(err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})

	usage, err := Attachment().Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if usage.FileCount != 2 || usage.TotalSize != 7168 || usage.QuotaMb != 0 {
		t.Fatalf("usage = %+v, want 2 active files, 7168 bytes including the recycle bin and no quota", usage)
	}
	// 上传前的前端预检使用与服务端相同的大小和后缀限制（租户未设置时继承平台）。
	if usage.MaxSizeMb != 100 || !slices.Contains(usage.AllowedExt, ".png") {
		t.Fatalf("usage must carry the upload limits, got %+v", usage)
	}
}
