package cron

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

		{"cron log", "任务日志不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := NewCronService().LogDetail(ctx, missingID)
			return err
		}},

		{"run cron", "定时任务不存在", func(ctx context.Context, tx gdb.TX) error {
			return NewCronService().RunNow(ctx, missingID, "missing-cron-request-12345")
		}},
		{"enable cron", "定时任务不存在", func(ctx context.Context, tx gdb.TX) error {
			return NewCronService().SetStatus(ctx, []int64{missingID}, 1)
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
