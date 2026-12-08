package system

import (
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	systemrole "vogo/internal/service/system/role"
)

func TestValidateRoleIdentityProtection(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		superRole := systemrole.RoleProtectionState{
			TenantId:  consts.DefaultTenantId,
			Code:      consts.RoleCodePlatformSuperAdmin,
			IsBuiltin: true,
		}

		t.AssertNE(systemrole.ValidateRoleCreate(consts.RoleCodePlatformSuperAdmin), nil)
		t.AssertNE(systemrole.ValidateRoleCreate(consts.RoleCodePlatformAdmin), nil)
		t.AssertNE(systemrole.ValidateRoleCreate(consts.RoleCodeTenantAdmin), nil)
		t.AssertNil(systemrole.ValidateRoleCreate("auditor"))
		t.AssertNE(systemrole.ValidateRoleUpdate(superRole, "other", systemaccess.DataScopeAll, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(systemrole.ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeSelf, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(systemrole.ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil), nil)

		future := gtime.New(time.Now().Add(time.Hour))
		t.AssertNE(systemrole.ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeAll, consts.StatusEnabled, future, nil), nil)
		t.AssertNE(systemrole.ValidateRoleDelete(superRole), nil)

		customRole := systemrole.RoleProtectionState{TenantId: "tenant_a", Code: "auditor"}
		t.AssertNil(systemrole.ValidateRoleUpdate(customRole, "auditor_v2", systemaccess.DataScopeSelf, consts.StatusDisabled, nil, nil))
		t.AssertNil(systemrole.ValidateRoleDelete(customRole))
	})
}

func TestBuiltInRoleProtectionIsAppliedAcrossManagementLifecycle(t *testing.T) {
	roleSource := readAccountValiditySource(t, "role/role.go")
	userSource := readAccountValiditySource(t, "user/user.go")
	menuSource := readAccountValiditySource(t, "menu/menu.go")

	for _, snippet := range []string{
		"ValidateRoleCreate(",
		"ValidateRoleUpdate(",
		"ValidateRoleDelete(",
		"IsBuiltin",
	} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"LockPlatformSuperAdminRole(",
		"ValidateLastPlatformSuperAdmin(",
	} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	accessCodeSource := readAccountValiditySource(t, "access/access_code.go")
	if strings.Contains(menuSource, `code == "super"`) || strings.Contains(accessCodeSource, `code == "super"`) {
		t.Fatal("legacy super role code must not remain in authorization")
	}
}

func TestValidateLastPlatformSuperAdminSurvival(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(systemguard.ValidateLastPlatformSuperAdmin(true, false, 0), nil)
		t.AssertNil(systemguard.ValidateLastPlatformSuperAdmin(true, false, 1))
		t.AssertNil(systemguard.ValidateLastPlatformSuperAdmin(true, true, 0))
		t.AssertNil(systemguard.ValidateLastPlatformSuperAdmin(false, false, 0))
	})
}

func TestPlatformSuperAdminPermanentAccountDefinition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Now()
		past := gtime.New(now.Add(-time.Hour))
		future := gtime.New(now.Add(time.Hour))

		t.Assert(systemguard.IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, nil), true)
		t.Assert(systemguard.IsPermanentPlatformSuperAdminAccount(consts.StatusDisabled, nil, nil), false)
		t.Assert(systemguard.IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, past, nil), false)
		t.Assert(systemguard.IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future), false)
		t.AssertNE(
			systemguard.ValidateLastPlatformSuperAdmin(
				true,
				systemguard.IsPermanentPlatformSuperAdminAccount(consts.StatusEnabled, nil, future),
				0,
			),
			nil,
		)
	})
}

// 内置角色（平台超级管理员、租户管理员）停用或设有效期会让管理员失去登录管理的能力。
func TestBuiltinRolesStayEnabledAndPermanent(t *testing.T) {
	admin := systemrole.RoleProtectionState{TenantId: "tenant_a", Code: consts.RoleCodeTenantAdmin, IsBuiltin: true}
	if err := systemrole.ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil); err == nil {
		t.Fatal("a built-in role must not be disabled")
	}
	until := gtime.Now().AddDate(0, 0, 7)
	if err := systemrole.ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusEnabled, nil, until); err == nil {
		t.Fatal("a built-in role must not expire")
	}
	if err := systemrole.ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusEnabled, nil, nil); err != nil {
		t.Fatalf("an enabled permanent built-in role is valid: %v", err)
	}
	custom := systemrole.RoleProtectionState{TenantId: "tenant_a", Code: "auditor"}
	if err := systemrole.ValidateRoleUpdate(custom, custom.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil); err != nil {
		t.Fatalf("custom roles can be disabled: %v", err)
	}
}

// 停用或过期的角色改成稍后才生效、延长有效期、提前生效，到点后都会重新授出它的权限，要按重新授出检查。
func TestRoleValidityGainsAreTreatedAsGrants(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		past := gtime.New(time.Now().Add(-time.Hour))
		future := gtime.New(time.Now().Add(time.Minute))
		later := gtime.New(time.Now().Add(time.Hour))

		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, nil), true)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, future, nil), true)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, nil, past, consts.StatusEnabled, future, nil), true)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusDisabled, future, nil, consts.StatusEnabled, future, nil), true)
		// 提前生效、推后或清空失效时间都会多出生效的时间。
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, future, nil, consts.StatusEnabled, nil, nil), true)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, later), true)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, nil), true)
		// 只缩短或保持不变不是重新授出。
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, future, nil), false)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, nil, later, consts.StatusEnabled, nil, future), false)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusEnabled, past, nil, consts.StatusEnabled, nil, nil), false)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusDisabled, nil, nil), false)
		t.Assert(systemguard.RoleGainsEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusEnabled, nil, past), false)
	})
}

// 停用、新设或提前失效时间、推迟生效会让角色在将来某时刻失效，按停用检查。
func TestRoleValidityLossesAreTreatedAsDisabling(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		past := gtime.New(time.Now().Add(-time.Hour))
		future := gtime.New(time.Now().Add(time.Minute))
		later := gtime.New(time.Now().Add(time.Hour))

		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusDisabled, nil, nil), true)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, nil, later), true)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, later, consts.StatusEnabled, nil, future), true)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, future, nil, consts.StatusEnabled, later, nil), true)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, future, nil), true)
		// 延长、提前生效或本来就不会再生效的角色不算失效。
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, future, consts.StatusEnabled, nil, later), false)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, later, nil, consts.StatusEnabled, future, nil), false)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, past, consts.StatusEnabled, nil, past), false)
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusDisabled, nil, nil, consts.StatusDisabled, nil, later), false)
		// 生效时间改到过去不影响以后的生效时间。
		t.Assert(systemguard.RoleLosesEffectiveTime(consts.StatusEnabled, nil, nil, consts.StatusEnabled, past, nil), false)
	})
}
