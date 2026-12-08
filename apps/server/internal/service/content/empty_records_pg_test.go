package content

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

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
		{"document category", "文档分类不存在", func(ctx context.Context, tx gdb.TX) error {
			return ValidateDocumentCategoryTx(ctx, tx, tenantID, missingID, false)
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

func TestSingleRecordQueriesPreserveDatabaseErrorsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	for _, test := range []struct {
		name string
		run  func(context.Context, gdb.TX) error
	}{
		{"document category", func(ctx context.Context, tx gdb.TX) error {
			return ValidateDocumentCategoryTx(ctx, tx, tenantID, snowflake.GenID(), false)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {

				if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO pg_catalog"); err != nil {
					return err
				}
				return test.run(ctx, tx)
			})
			var cause *pq.Error
			if !errors.As(err, &cause) || (cause.Code != "42P01" && cause.Code != "25P02") {
				t.Fatalf("database failure was hidden or relabeled: %v", err)
			}
		})
	}
}
