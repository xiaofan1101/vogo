package middleware

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestCanAccessPlatformOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(canAccessPlatformOnly("default"), true)
		t.Assert(canAccessPlatformOnly("tenant_a"), false)
		t.Assert(canAccessPlatformOnly(""), false)
	})
}
