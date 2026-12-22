package identity

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 维护期间租户的数据只能看不能改：目录里的新员工第一次用企业身份源登录，不会自动开户，提示租户维护中。
func TestIdentityLoginDoesNotCreateAccountsDuringMaintenancePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	sourceID := snowflake.GenID()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO shared.admin_identity_source (id, tenant_id, name, kind, status, version, auto_create) VALUES ($1, $2, 'Okta', 'okta', 1, 1, true)`, []any{sourceID, tenant}},
		{`INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, []any{tenant}},
	} {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenant)
	})
	var source entity.AdminIdentitySource
	if err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		source, err = sourceTx(ctx, tx, sourceID, false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	user := directory.User{ID: "newcomer", Username: fmt.Sprintf("newcomer_%d", sourceID), Name: "新员工", Active: true}
	_, err := completeIdentityLogin(ctx, source, directory.Config{Kind: "okta"}, user)
	if message, _ := inputerror.Message(err); message.Key != "tenancy.tenant_in_maintenance" {
		t.Fatalf("identity login during maintenance = %v, want tenancy.tenant_in_maintenance", err)
	}
	created, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.admin_user WHERE tenant_id=$1 AND username=$2", tenant, user.Username)
	if err != nil || created.Int() != 0 {
		t.Fatalf("an account was created during maintenance: %d (%v)", created.Int(), err)
	}
}
