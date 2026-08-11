package service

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
