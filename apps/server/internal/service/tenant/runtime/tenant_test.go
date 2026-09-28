package runtime

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestNormalizeTenantHost(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeTenantHost("Acme.Example.com:443"), "acme.example.com")
		t.Assert(normalizeTenantHost(" acme.example.com "), "acme.example.com")
	})
}

func TestBuildTenantPublicConfigQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := buildTenantPublicConfigQuery("deleted_at IS NULL AND id = $1")

		t.Assert(strings.Contains(strings.ToLower(query), "limit 1"), false)
		t.Assert(strings.Contains(query, "deleted_at IS NULL AND id = $1"), true)
		t.Assert(strings.Contains(query, "to_jsonb(t)->>'system_name'"), true)
	})
}

func TestShouldFallbackTenantPublicConfigToDefault(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "127.0.0.1", sql.ErrNoRows), true)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("default", "127.0.0.1", sql.ErrNoRows), false)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "", sql.ErrNoRows), false)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "127.0.0.1", fmt.Errorf("db error")), false)
	})
}

func TestEffectiveQuotaLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(effectiveQuotaLimit(10, nil), int64(10))

		override := int64(3)
		t.Assert(effectiveQuotaLimit(10, &override), int64(3))

		unlimited := int64(0)
		t.Assert(effectiveQuotaLimit(10, &unlimited), int64(0))
	})
}

func TestQuotaExceeded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quotaExceeded(0, 100, 1), false)
		t.Assert(quotaExceeded(10, 9, 1), false)
		t.Assert(quotaExceeded(10, 10, 1), true)
		t.Assert(quotaExceeded(10, 9, 2), true)
	})
}

func TestQuotaUsageLevel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quotaUsageLevel(0, 99), "")
		t.Assert(quotaUsageLevel(100, 79), "")
		t.Assert(quotaUsageLevel(100, 80), "80")
		t.Assert(quotaUsageLevel(100, 90), "90")
		t.Assert(quotaUsageLevel(100, 100), "100")
		t.Assert(quotaUsageLevel(100, 150), "100")
	})
}
