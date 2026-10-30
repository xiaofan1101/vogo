package system

import (
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
)

func TestValidateRoleIdentityProtection(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		superRole := roleProtectionState{
			TenantId:  consts.DefaultTenantId,
			Code:      consts.RoleCodePlatformSuperAdmin,
			IsBuiltin: true,
		}

		t.AssertNE(validateRoleCreate(consts.RoleCodePlatformSuperAdmin), nil)
		t.AssertNE(validateRoleCreate(consts.RoleCodePlatformAdmin), nil)
		t.AssertNE(validateRoleCreate(consts.RoleCodeTenantAdmin), nil)
		t.AssertNil(validateRoleCreate("auditor"))
		t.AssertNE(validateRoleUpdate(superRole, "other", DataScopeAll, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(validateRoleUpdate(superRole, superRole.Code, DataScopeSelf, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(validateRoleUpdate(superRole, superRole.Code, DataScopeAll, consts.StatusDisabled, nil, nil), nil)

		future := gtime.New(time.Now().Add(time.Hour))
		t.AssertNE(validateRoleUpdate(superRole, superRole.Code, DataScopeAll, consts.StatusEnabled, future, nil), nil)
		t.AssertNE(validateRoleDelete(superRole), nil)

		customRole := roleProtectionState{TenantId: "tenant_a", Code: "auditor"}
		t.AssertNil(validateRoleUpdate(customRole, "auditor_v2", DataScopeSelf, consts.StatusDisabled, nil, nil))
		t.AssertNil(validateRoleDelete(customRole))
	})
}

func TestBuiltInRoleProtectionIsAppliedAcrossManagementLifecycle(t *testing.T) {
	roleSource := readAccountValiditySource(t, "role.go")
	userSource := readAccountValiditySource(t, "user.go")
	menuSource := readAccountValiditySource(t, "menu.go")

	for _, snippet := range []string{
		"validateRoleCreate(",
		"validateRoleUpdate(",
		"validateRoleDelete(",
		"IsBuiltin",
	} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"lockPlatformSuperAdminRole(",
		"validateLastPlatformSuperAdmin(",
	} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	if strings.Contains(menuSource, `code == "super"`) {
		t.Fatal("legacy super role code must not remain in authorization")
	}
}

func TestValidateLastPlatformSuperAdminSurvival(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(validateLastPlatformSuperAdmin(true, false, 0), nil)
		t.AssertNil(validateLastPlatformSuperAdmin(true, false, 1))
		t.AssertNil(validateLastPlatformSuperAdmin(true, true, 0))
		t.AssertNil(validateLastPlatformSuperAdmin(false, false, 0))
	})
}

func TestPlatformSuperAdminPermanentAccountDefinition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Now()
		past := gtime.New(now.Add(-time.Hour))
		future := gtime.New(now.Add(time.Hour))

		t.Assert(isPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, nil), true)
		t.Assert(isPermanentPlatformSuperAdminAccount(consts.StatusDisabled, nil, nil), false)
		t.Assert(isPermanentPlatformSuperAdminAccount(consts.StatusEnabled, past, nil), false)
		t.Assert(isPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future), false)
		t.AssertNE(
			validateLastPlatformSuperAdmin(
				true,
				isPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future),
				0,
			),
			nil,
		)
	})
}

// 内置角色（平台超级管理员、租户管理员）停用或设有效期会让管理员失去登录管理的能力。
func TestBuiltinRolesStayEnabledAndPermanent(t *testing.T) {
	admin := roleProtectionState{TenantId: "tenant_a", Code: consts.RoleCodeTenantAdmin, IsBuiltin: true}
	if err := validateRoleUpdate(admin, admin.Code, DataScopeAll, consts.StatusDisabled, nil, nil); err == nil {
		t.Fatal("a built-in role must not be disabled")
	}
	until := gtime.Now().AddDate(0, 0, 7)
	if err := validateRoleUpdate(admin, admin.Code, DataScopeAll, consts.StatusEnabled, nil, until); err == nil {
		t.Fatal("a built-in role must not expire")
	}
	if err := validateRoleUpdate(admin, admin.Code, DataScopeAll, consts.StatusEnabled, nil, nil); err != nil {
		t.Fatalf("an enabled permanent built-in role is valid: %v", err)
	}
	custom := roleProtectionState{TenantId: "tenant_a", Code: "auditor"}
	if err := validateRoleUpdate(custom, custom.Code, DataScopeAll, consts.StatusDisabled, nil, nil); err != nil {
		t.Fatalf("custom roles can be disabled: %v", err)
	}
}

// 停用或过期的角色改成稍后才生效，到点后同样会重新授出它的菜单和数据范围，要按重新启用检查。
func TestScheduledRoleReactivationIsTreatedAsReactivation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		past := gtime.New(time.Now().Add(-time.Hour))
		future := gtime.New(time.Now().Add(time.Minute))

		t.Assert(roleReactivated(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, nil), true)
		t.Assert(roleReactivated(consts.StatusDisabled, nil, nil, consts.StatusEnabled, future, nil), true)
		t.Assert(roleReactivated(consts.StatusEnabled, nil, past, consts.StatusEnabled, future, nil), true)
		t.Assert(roleReactivated(consts.StatusDisabled, future, nil, consts.StatusEnabled, future, nil), true)
		// 已经启用（含等待生效）的角色调整时间不是重新授出。
		t.Assert(roleReactivated(consts.StatusEnabled, future, nil, consts.StatusEnabled, nil, nil), false)
		t.Assert(roleReactivated(consts.StatusEnabled, nil, nil, consts.StatusEnabled, future, nil), false)
		t.Assert(roleReactivated(consts.StatusDisabled, nil, nil, consts.StatusDisabled, nil, nil), false)
		t.Assert(roleReactivated(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, past), false)
	})
}
