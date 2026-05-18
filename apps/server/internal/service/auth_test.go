package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"golang.org/x/crypto/bcrypt"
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

func TestDefaultSeedPasswordHashMatchesDocumentedPassword(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seedHash := "$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC"
		t.AssertNil(bcrypt.CompareHashAndPassword([]byte(seedHash), []byte("123456")))
	})
}
