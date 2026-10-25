package system

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/model"
)

func TestHasPlatformSuperRoleCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(hasPlatformSuperRoleCode("default", []string{"superadmin"}), true)
		t.Assert(hasPlatformSuperRoleCode("default", []string{"admin", "superadmin"}), true)
		t.Assert(hasPlatformSuperRoleCode("tenant_a", []string{"superadmin"}), false)
		t.Assert(hasPlatformSuperRoleCode("default", []string{"admin", "tenant_admin"}), false)
		t.Assert(hasPlatformSuperRoleCode("default", []string{}), false)
	})
}

func TestMenuButtonRequiresPermissionCode(t *testing.T) {
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeButton, AuthCode: "  "}); err == nil {
		t.Fatal("a permission button without a permission code grants nothing and must be rejected")
	}
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeButton, AuthCode: "system:user:add"}); err != nil {
		t.Fatalf("button with a permission code must be accepted: %v", err)
	}
	if err := validateMenuEditInput(&model.MenuEditInput{Type: menuTypeMenu}); err != nil {
		t.Fatalf("pages do not need a permission code: %v", err)
	}
}
