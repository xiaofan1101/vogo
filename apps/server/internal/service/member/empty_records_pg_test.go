package member

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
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

		{"member level", "会员等级不存在", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberLevel(ctx, tx, tenantID, missingID, 0)
		}},
		{"member group", "会员分组不存在", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberGroup(ctx, tx, tenantID, missingID)
		}},
		{"member avatar", "头像", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberAvatarAttachment(ctx, tx, tenantID, missingID, missingID, 0)
		}},

		{"member session", "会员会话已失效", func(ctx context.Context, tx gdb.TX) error {
			_, err := validatePortalMemberTx(ctx, tx, model.MemberPortalAuthenticatedInput{
				TenantId: tenantID, MemberId: missingID, Username: "missing", SessionId: "missing", SessionVersion: 1,
			}, false)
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
	missingID := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	for _, test := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"member level", func(ctx context.Context) error { return NewMemberService().LevelDelete(ctx, []int64{missingID}) }},
		{"member group", func(ctx context.Context) error { return NewMemberService().GroupDelete(ctx, []int64{missingID}) }},
		{"member menu", func(ctx context.Context) error { return NewMemberService().MenuDelete(ctx, []int64{missingID}) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error { return test.run(ctx) })
			if err != nil {
				t.Fatalf("deleting an absent record must be a no-op: %v", err)
			}
		})
	}
}
