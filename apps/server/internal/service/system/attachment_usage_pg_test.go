package system

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestAttachmentUsageCountsOnlyActiveTenantFilesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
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
			utility.GenID(), tenantID, row.size); err != nil {
			t.Fatal(err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})

	usage, err := Attachment().Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if usage.FileCount != 2 || usage.TotalSize != 3072 || usage.QuotaMb != 0 {
		t.Fatalf("usage = %+v, want 2 active files, 3072 bytes and no quota", usage)
	}
}
