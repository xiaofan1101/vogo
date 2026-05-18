package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestHasSuperRoleCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(hasSuperRoleCode([]string{"super"}), true)
		t.Assert(hasSuperRoleCode([]string{"admin", "super"}), true)
		t.Assert(hasSuperRoleCode([]string{"admin", "tenant_admin"}), false)
		t.Assert(hasSuperRoleCode([]string{}), false)
	})
}
