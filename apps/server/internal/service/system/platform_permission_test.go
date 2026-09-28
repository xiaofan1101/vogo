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
