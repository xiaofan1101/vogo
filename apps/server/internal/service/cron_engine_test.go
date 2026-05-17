package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestCronTaskKeyUsesTenantScope(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(cronTaskKey("tenant_a", 10), "tenant_a:10")
		t.Assert(cronTaskKey("", 10), "default:10")
	})
}

func TestIsGlobalCronFunc(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isGlobalCronFunc("cleanExpiredLogs"), true)
		t.Assert(isGlobalCronFunc("tenant_expire_check"), true)
		t.Assert(isGlobalCronFunc("customTenantJob"), false)
	})
}
