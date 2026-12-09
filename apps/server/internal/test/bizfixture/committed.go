package bizfixture

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// dataScopeAll 是「全部数据」范围（access.DataScopeAll）；access 包的测试引用本包，这里不能反过来引用 access。
const dataScopeAll = 1

// committedTenantTables 是已提交测试租户会写到的后台账号、角色、菜单表，测试结束按租户删干净。
var committedTenantTables = []string{"admin_role_menu", "admin_role_dept", "admin_user_role", "admin_menu", "admin_role", "admin_user"}

// CommittedTenant 是一个已提交的测试租户，里面有内置租户管理员角色（全部数据范围）和持有它的操作人。
// 并发测试的另一方在自己的事务里只看得到已提交的数据，所以不能用 With 的事务。
type CommittedTenant struct {
	ID        string
	Actor     int64
	AdminRole int64
}

// NewCommittedTenant 建租户、租户管理员角色和操作人并提交，测试结束删除。
func NewCommittedTenant(t *testing.T) CommittedTenant {
	t.Helper()
	ct := CommittedTenant{ID: pgtest.NewTenant(t), Actor: snowflake.GenID(), AdminRole: snowflake.GenID()}
	t.Cleanup(func() {
		for _, table := range committedTenantTables {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id = $1", ct.ID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: ct.AdminRole, TenantId: ct.ID, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin,
			IsBuiltin: true, DataScope: dataScopeAll, Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: ct.Actor, TenantId: ct.ID, Username: fmt.Sprintf("tenant_admin_%d", ct.Actor),
			Password: "unusable-test-hash", RealName: "租户管理员", Status: consts.StatusEnabled}).Insert(); err != nil {
			return err
		}
		_, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: ct.ID, UserId: ct.Actor, RoleId: ct.AdminRole}).Insert()
		return err
	})
	return ct
}

// ActorContext 是操作人的请求上下文，不带调用方的事务。
func (ct CommittedTenant) ActorContext() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: ct.ID, UserID: ct.Actor})
}

// Commit 在测试租户的事务里执行 write 并提交。
func (ct CommittedTenant) Commit(t *testing.T, write func(ctx context.Context, tx gdb.TX) error) {
	t.Helper()
	if err := tenancy.Service().WithTenantContext(context.Background(), ct.ID, write); err != nil {
		t.Fatalf("commit test tenant rows: %v", err)
	}
}
