package pgtest

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/utility/snowflake"
)

func NewTenant(t *testing.T) string {
	t.Helper()
	if os.Getenv(RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	ctx := context.Background()
	tenantID := "empty_scan_" + strconv.FormatInt(snowflake.GenID(), 10)
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name, status)
		VALUES ($1, $2, 1)`, tenantID, "empty result regression"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, query := range []string{
			"DELETE FROM shared.sys_cron_log WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment_chunk_part WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment_chunk_upload WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1",
			"DELETE FROM public.tenant WHERE id=$1",
		} {
			if _, err := g.DB().Exec(ctx, query, tenantID); err != nil {
				t.Errorf("cleanup empty-result fixture: %v", err)
			}
		}
	})
	return tenantID
}
