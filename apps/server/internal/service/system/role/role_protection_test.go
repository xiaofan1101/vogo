package role

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	systemaccess "vogo/internal/service/system/access"
)

func TestValidateRoleIdentityProtection(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		superRole := RoleProtectionState{
			TenantId:  consts.DefaultTenantId,
			Code:      consts.RoleCodePlatformSuperAdmin,
			IsBuiltin: true,
		}

		t.AssertNE(ValidateRoleCreate(consts.RoleCodePlatformSuperAdmin), nil)
		t.AssertNE(ValidateRoleCreate(consts.RoleCodePlatformAdmin), nil)
		t.AssertNE(ValidateRoleCreate(consts.RoleCodeTenantAdmin), nil)
		t.AssertNil(ValidateRoleCreate("auditor"))
		t.AssertNE(ValidateRoleUpdate(superRole, "other", systemaccess.DataScopeAll, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeSelf, consts.StatusEnabled, nil, nil), nil)
		t.AssertNE(ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil), nil)

		future := gtime.New(time.Now().Add(time.Hour))
		t.AssertNE(ValidateRoleUpdate(superRole, superRole.Code, systemaccess.DataScopeAll, consts.StatusEnabled, future, nil), nil)
		t.AssertNE(ValidateRoleDelete(superRole), nil)

		customRole := RoleProtectionState{TenantId: "tenant_a", Code: "auditor"}
		t.AssertNil(ValidateRoleUpdate(customRole, "auditor_v2", systemaccess.DataScopeSelf, consts.StatusDisabled, nil, nil))
		t.AssertNil(ValidateRoleDelete(customRole))
	})
}

// 内置角色（平台超级管理员、租户管理员）停用或设有效期会让管理员失去登录管理的能力。
func TestBuiltinRolesStayEnabledAndPermanent(t *testing.T) {
	admin := RoleProtectionState{TenantId: "tenant_a", Code: consts.RoleCodeTenantAdmin, IsBuiltin: true}
	if err := ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil); err == nil {
		t.Fatal("a built-in role must not be disabled")
	}
	until := gtime.Now().AddDate(0, 0, 7)
	if err := ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusEnabled, nil, until); err == nil {
		t.Fatal("a built-in role must not expire")
	}
	if err := ValidateRoleUpdate(admin, admin.Code, systemaccess.DataScopeAll, consts.StatusEnabled, nil, nil); err != nil {
		t.Fatalf("an enabled permanent built-in role is valid: %v", err)
	}
	custom := RoleProtectionState{TenantId: "tenant_a", Code: "auditor"}
	if err := ValidateRoleUpdate(custom, custom.Code, systemaccess.DataScopeAll, consts.StatusDisabled, nil, nil); err != nil {
		t.Fatalf("custom roles can be disabled: %v", err)
	}
}
