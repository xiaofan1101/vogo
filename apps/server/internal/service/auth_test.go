package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestNormalizeTenantId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeTenantId(""), "default")
		t.Assert(normalizeTenantId("  "), "default")
		t.Assert(normalizeTenantId("tenant_a"), "tenant_a")
	})
}

func TestLoginLogStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(loginLogStatus(true), 1)
		t.Assert(loginLogStatus(false), 2)
	})
}

func TestVerifyPassword(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		hash, err := Auth().HashPassword("old-password")
		t.AssertNil(err)

		t.AssertNil(Auth().VerifyPassword(hash, "old-password"))
		t.AssertNE(Auth().VerifyPassword(hash, "wrong-password"), nil)
	})
}
