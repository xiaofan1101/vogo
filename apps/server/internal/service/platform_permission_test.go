package service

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
		t.Assert(isProtectedPlatformMenuRow("tenant:edit", ""), true)
		t.Assert(isProtectedPlatformMenuRow("dev:gen:execute", ""), true)
		t.Assert(isProtectedPlatformMenuRow("", "/tenant/list"), true)
		t.Assert(isProtectedPlatformMenuRow("", "/dev/gen"), true)
		t.Assert(isProtectedPlatformMenuRow("system:user:add", "/system/user"), false)
	})
}
