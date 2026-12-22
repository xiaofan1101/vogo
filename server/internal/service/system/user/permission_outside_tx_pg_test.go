package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 自己开事务的接口（transaction:"service"）在进入事务前读取操作人权限，此时没有请求事务。
func TestCurrentPermissionsAreReadOutsideATransactionPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"})
	fields, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil || !fields.CanView("system:user", "email") {
		t.Fatalf("the platform administrator's field permissions must be readable without a request transaction, got %v %v", fields, err)
	}
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil || scope.Scope != systemaccess.DataScopeAll {
		t.Fatalf("the platform administrator's data scope must be readable without a request transaction, got %+v %v", scope, err)
	}
}

// 新建用户的接口没有请求事务，必须能正常保存。
func TestUserEditWorksWithoutARequestTransactionPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"})
	username := fmt.Sprintf("no_tx_%d", snowflake.GenID())
	t.Cleanup(func() {
		ctx := context.Background()
		id, _ := g.DB().GetValue(ctx, "SELECT id FROM shared.admin_user WHERE tenant_id='default' AND username=$1", username)
		if id.Int64() == 0 {
			return
		}
		for _, table := range []string{"admin_user_role", "admin_user_data_scope", "admin_employee", "auth_session_version"} {
			_, _ = g.DB().Exec(ctx, "DELETE FROM shared."+table+" WHERE tenant_id='default' AND user_id=$1", id.Int64())
		}
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.admin_user WHERE id=$1", id.Int64())
	})
	if err := Default().Create(ctx, &model.UserCreateInput{Username: username, Password: "NoTxUser-9274!", RealName: "无事务", Email: "no-tx@example.com", Status: 1}); err != nil {
		t.Fatalf("creating a user without a request transaction must succeed, got %v", err)
	}
}
