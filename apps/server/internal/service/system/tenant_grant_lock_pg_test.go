package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	systemidentity "vogo/internal/service/system/identity"
	systemrole "vogo/internal/service/system/role"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// seedTenantRoles 在测试租户里建 count 个普通角色；除 nonMember 外，每个都以第二个管理员为成员。
func seedTenantRoles(t *testing.T, seed adminTenantSeed, count, nonMember int) []int64 {
	t.Helper()
	roles := make([]int64, count)
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, seed.tenant); err != nil {
			return err
		}
		for i := range roles {
			roles[i] = snowflake.GenID()
			if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roles[i], TenantId: seed.tenant, Name: fmt.Sprintf("授权锁角色%d", i), Code: fmt.Sprintf("grant_lock_%d", roles[i]), DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled}).Insert(); err != nil {
				return err
			}
			if i == nonMember {
				continue
			}
			if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: seed.tenant, UserId: seed.second, RoleId: roles[i]}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed tenant roles: %v", err)
	}
	return roles
}

// 会改变成员有效角色集合的写路径（移出、加入成员，停用、删除、编辑角色）都先取同一把租户级授权锁，
// 否则移出一个限制角色的同时停用另一个，两边各自读到对方改动前的成员字段，合起来就放宽了同一个成员。
func TestRoleWritesQueueOnTheTenantGrantLockPostgres(t *testing.T) {
	seed := seedTwoTenantAdmins(t)
	const addRole = 1
	roles := seedTenantRoles(t, seed, 5, addRole)
	ctx := context.Background()
	hold, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", systemguard.TenantGrantLockKey(seed.tenant)); err != nil {
		_ = hold.Rollback()
		t.Fatal(err)
	}
	actor := seed.as(seed.first)
	writes := []struct {
		name string
		run  func() error
	}{
		{"remove member", func() error { return systemrole.New().RemoveMembers(actor, roles[0], []int64{seed.second}) }},
		{"add member", func() error { return systemrole.New().AddMembers(actor, roles[addRole], []int64{seed.second}) }},
		{"disable role", func() error { return systemrole.New().SetStatus(actor, []int64{roles[2]}, consts.StatusDisabled) }},
		{"delete role", func() error { return systemrole.New().Delete(actor, []int64{roles[3]}) }},
		{"edit role validity", func() error {
			return systemrole.New().Update(actor, &model.RoleUpdateInput{Id: roles[4], RoleCreateInput: model.RoleCreateInput{Name: "授权锁角色4", Code: fmt.Sprintf("grant_lock_%d", roles[4]), DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled, ValidUntil: bizfixture.HoursFromNow(24)}})
		}},
	}
	results := make(chan error, len(writes))
	for _, write := range writes {
		go func() {
			if err := write.run(); err != nil {
				results <- fmt.Errorf("%s: %w", write.name, err)
				return
			}
			results <- nil
		}()
	}
	queued := waitForAdvisoryLockWaiters(len(writes))
	if err := hold.Rollback(); err != nil {
		t.Errorf("release the held lock: %v", err)
	}
	for range writes {
		if err := <-results; err != nil {
			t.Errorf("role write after the lock was released: %v", err)
		}
	}
	if !queued {
		t.Fatalf("all %d role writes must wait on the tenant grant lock", len(writes))
	}
}

// 保存身份源会增删映射、改变成员经映射得到的角色，与移出成员、停用角色同样要先排队取租户级授权锁，
// 否则两边各自看到另一个限制角色还在，合起来放宽了成员的字段。
func TestIdentitySourceSaveQueuesOnTheTenantGrantLockPostgres(t *testing.T) {
	seed := seedTwoTenantAdmins(t)
	ctx := context.Background()
	// 保存身份源要求身份源管理和映射权限，给测试租户的管理员角色补上这两个按钮。
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, seed.tenant); err != nil {
			return err
		}
		for _, code := range []string{"system:identity-source:manage", "system:identity-source:mapping"} {
			menuId := snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menuId, TenantId: seed.tenant, Name: code, Title: code, AuthCode: code, Type: 3, Status: 1, Pid: 0, Level: 1, TreePath: "0/"}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: seed.tenant, RoleId: seed.role, MenuId: menuId}).Insert(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("grant identity source buttons: %v", err)
	}
	hold, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", systemguard.TenantGrantLockKey(seed.tenant)); err != nil {
		_ = hold.Rollback()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := systemidentity.New().Update(seed.as(seed.first), model.IdentitySourceUpdateInput{Id: snowflake.GenID(), IdentitySourceCreateInput: model.IdentitySourceCreateInput{Name: "授权锁身份源", Status: 2, SyncInterval: 300, StaleSeconds: 60}})
		done <- err
	}()
	queued := waitForAdvisoryLockWaiters(1)
	if err := hold.Rollback(); err != nil {
		t.Errorf("release the held lock: %v", err)
	}
	result := <-done
	if !queued {
		t.Fatalf("saving an identity source must wait on the tenant grant lock, returned %v without waiting", result)
	}
}
