package exporttask

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMissingSingleRecordsReturnBusinessErrorsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	missingID := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: missingID})
	for _, test := range []struct {
		name string
		want string
		run  func(context.Context, gdb.TX) error
	}{

		{"export detail", "导出任务不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := ExportTask().Detail(ctx, missingID)
			return err
		}},
		{"export download", "导出文件不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := ExportTask().Download(ctx, missingID)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, test.run)
			if err == nil || errors.Is(err, sql.ErrNoRows) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("missing record: got %v, want business error containing %q", err, test.want)
			}
		})
	}
}
