package system

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestProtectedPlatformAuthCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isProtectedPlatformAuthCode("default", "tenant:edit"), false)
		t.Assert(isProtectedPlatformAuthCode("tenant_a", "tenant:edit"), true)
		t.Assert(isProtectedPlatformAuthCode("tenant_a", "tenant:package:edit"), true)
		t.Assert(isProtectedPlatformAuthCode("tenant_a", "dev:gen:execute"), true)
		t.Assert(isProtectedPlatformAuthCode("tenant_a", "system:user:add"), false)
		t.Assert(isProtectedPlatformAuthCode("tenant_a", ""), false)
	})
}

func TestProtectedPlatformMenuRow(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(IsProtectedPlatformMenuRow("tenant:edit", ""), true)
		t.Assert(IsProtectedPlatformMenuRow("dev:gen:execute", ""), true)
		t.Assert(IsProtectedPlatformMenuRow("", "/tenant/list"), true)
		t.Assert(IsProtectedPlatformMenuRow("", "/dev/gen"), true)
		t.Assert(IsProtectedPlatformMenuRow("system:user:add", "/system/user"), false)
	})
}

func TestPlatformOnlySystemModulesAreProtected(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, code := range []string{"system:menu:add", "system:menu:deleted:list", "system:cron:run", "system:storage-config:edit"} {
			t.Assert(isProtectedPlatformAuthCode("tenant_a", code), true)
			t.Assert(isProtectedPlatformAuthCode("default", code), false)
		}
		for _, path := range []string{"/system/menu", "/system/cron", "/system/storage-config"} {
			t.Assert(IsProtectedPlatformMenuRow("", path), true)
		}
		t.Assert(IsProtectedPlatformMenuRow("", "/system"), false)
		t.Assert(IsProtectedPlatformMenuRow("", "/system/config"), false)
		t.Assert(IsProtectedPlatformMenuRow("system:config:edit", ""), false)
	})
}
