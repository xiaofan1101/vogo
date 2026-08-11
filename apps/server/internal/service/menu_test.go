package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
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
