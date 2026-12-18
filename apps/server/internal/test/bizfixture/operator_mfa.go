package bizfixture

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/envelope"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// EnableOperatorMfa 在测试账号上绑定一个新的验证器，返回当前时间步的动态码。
func EnableOperatorMfa(ctx context.Context, tx gdb.TX, tenant string, id int64) (string, error) {
	secret, err := accountmfa.GenerateSecret()
	if err != nil {
		return "", err
	}
	sealed, err := envelope.Encrypt(ctx, secret, envelope.Binding{TenantID: tenant, EntityID: id, Purpose: accountmfa.SecretPurpose})
	if err != nil {
		return "", err
	}
	_, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: id}).Data(do.AdminUser{MfaEnabledAt: gtime.Now(), MfaSecret: sealed, MfaLastUsedStep: 0}).Update()
	if err != nil {
		return "", err
	}
	return accountmfa.CodeAt(secret, accountmfa.StepAt(time.Now())), nil
}

// WithMfaOperator 只提前提交操作人，保证复核的独立事务可以锁定该行。角色与业务数据仍随夹具回滚。
func WithMfaOperator(t *testing.T, test func(context.Context, gdb.TX, Fixture) error) {
	t.Helper()
	pgtest.RequireDB(t)
	const tenant = consts.DefaultTenantId
	id := snowflake.GenID()
	var code string
	err := tenancy.Service().WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: tenant, Username: fmt.Sprintf("mfa_operator_%d", id), Password: "unusable-test-hash", RealName: "复核测试", Status: consts.StatusEnabled}).Insert()
		if err != nil {
			return err
		}
		code, err = EnableOperatorMfa(ctx, tx, tenant, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(context.Background(), tenant, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: tenant, Id: id}).Delete()
			return err
		}); err != nil {
			t.Error(err)
		}
	})
	withActor(t, id, func(ctx context.Context, tx gdb.TX, f Fixture) error {
		f.OperatorCode = code
		return test(ctx, tx, f)
	})
}
