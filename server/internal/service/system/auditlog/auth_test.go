package auditlog

import (
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	systemaccess "vogo/internal/service/system/access"
	systemcredential "vogo/internal/service/system/credential"
)

func TestNormalizeTenantId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(bizctx.NormalizeTenantID(""), "default")
		t.Assert(bizctx.NormalizeTenantID("  "), "default")
		t.Assert(bizctx.NormalizeTenantID("tenant_a"), "tenant_a")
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
		hash, err := systemcredential.HashPassword("old-password")
		t.AssertNil(err)

		t.AssertNil(systemcredential.VerifyPassword(hash, "old-password"))
		t.AssertNE(systemcredential.VerifyPassword(hash, "wrong-password"), nil)
	})
}

func TestAuthSessionExpiredErrorUsesUnauthorizedCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		err := systemaccess.AuthSessionExpiredError()

		t.Assert(gerror.Code(err).Code(), consts.CodeNotLoggedIn)
		t.Assert(err.Error(), "会话已过期，请重新登录")
	})
}

func TestDefaultSeedPasswordHashMatchesDocumentedPassword(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seedHash := "$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC"
		t.AssertNil(bcrypt.CompareHashAndPassword([]byte(seedHash), []byte("123456")))
	})
}
