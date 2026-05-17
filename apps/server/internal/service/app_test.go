package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestNormalizeAppCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		code, err := normalizeAppCode(" Demo_App-01 ")
		t.AssertNil(err)
		t.Assert(code, "demo_app-01")

		_, err = normalizeAppCode("../bad")
		t.AssertNE(err, nil)
	})
}

func TestTenantScopedTablesIncludeSysApp(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, ok := tenantScopedTableSet["sys_app"]
		t.Assert(ok, true)
	})
}
