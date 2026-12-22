package tenant

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	tenantrenewal "vogo/internal/service/tenant/renewal"
)

func TestCalculateRenewExpireAt(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)

		expireAt, err := tenantrenewal.CalculateRenewExpireAt("", 1, now)
		t.AssertNil(err)
		t.Assert(expireAt, now.AddDate(0, 1, 0))

		current := now.AddDate(0, 2, 0).Format(time.RFC3339)
		expireAt, err = tenantrenewal.CalculateRenewExpireAt(current, 3, now)
		t.AssertNil(err)
		t.Assert(expireAt, now.AddDate(0, 5, 0))

		_, err = tenantrenewal.CalculateRenewExpireAt(current, 0, now)
		t.AssertNE(err, nil)
	})
}

func TestTenantArchivePurgeAfter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		t.Assert(tenantArchivePurgeAfter(now), now.AddDate(0, 0, 30))
	})
}

func TestTenantTimeORMConversionKeepsUTCAPIFormat(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		value, err := parseTenantGTime("2026-08-30T08:30:00+08:00")
		t.AssertNil(err)
		t.Assert(formatTenantGTime(value), "2026-08-30T00:30:00Z")

		empty, err := parseTenantGTime("")
		t.AssertNil(err)
		t.AssertNil(empty)
		t.Assert(formatTenantGTime(empty), "")
	})
}
