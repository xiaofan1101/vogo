package sms

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestMissingSingleRecordsReturnBusinessErrorsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	missingID := utility.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: missingID})
	for _, test := range []struct {
		name string
		want string
		run  func(context.Context, gdb.TX) error
	}{

		{"sms template", "短信模板不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := SMS().Preview(ctx, &model.SmsPreviewInput{TemplateId: missingID})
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

func TestMissingDeletesAreIdempotentPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	missingID := utility.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	for _, test := range []struct {
		name string
		run  func(context.Context) error
	}{

		{"sms variable", func(ctx context.Context) error { return SMS().VariableDelete(ctx, []int64{missingID}) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error { return test.run(ctx) })
			if err != nil {
				t.Fatalf("deleting an absent record must be a no-op: %v", err)
			}
		})
	}
}
