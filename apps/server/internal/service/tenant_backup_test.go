package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantBackupFileNameUsesSafeTenantIdAndTimestamp(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		name, err := tenantBackupFileName("tenant_a", now)
		t.AssertNil(err)
		t.Assert(name, "tenant_a-20260517101112.json")

		_, err = tenantBackupFileName("../tenant", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupPathStaysUnderTenantDirectory(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		path, err := tenantBackupPath("/var/vogo/backups", "tenant_a", now)
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/tenant_a-20260517101112.json")

		_, err = tenantBackupPath("/var/vogo/backups", "bad/tenant", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupDownloadPathMustStayUnderRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		path, err := validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/backups/tenant_a/backup.json")
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/backup.json")

		_, err = validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/other/backup.json")
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupObjectKeyIsTenantScoped(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key, err := tenantBackupObjectKey("tenant_a", "/var/vogo/backups/tenant_a/tenant_a-20260517101112.json")
		t.AssertNil(err)
		t.Assert(key, "tenant-backups/tenant_a/tenant_a-20260517101112.json")

		_, err = tenantBackupObjectKey("../tenant", "/var/vogo/backups/tenant_a/backup.json")
		t.AssertNE(err, nil)
	})
}

func TestTenantRestoreRewriterRewritesTenantIdsAndReferences(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(1000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		users, err := rewriter.rewriteRows("admin_user", json.RawMessage(`[{"id":11,"tenant_id":"tenant_a","username":"admin"}]`))
		t.AssertNil(err)
		roles, err := rewriter.rewriteRows("admin_role", json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","name":"管理员"}]`))
		t.AssertNil(err)
		userRoles, err := rewriter.rewriteRows("admin_user_role", json.RawMessage(`[{"id":31,"tenant_id":"tenant_a","user_id":11,"role_id":21}]`))
		t.AssertNil(err)

		t.Assert(string(users), `[{"id":1001,"tenant_id":"tenant_b","username":"admin"}]`)
		t.Assert(string(roles), `[{"id":1002,"name":"管理员","tenant_id":"tenant_b"}]`)
		t.Assert(string(userRoles), `[{"id":1003,"role_id":1002,"tenant_id":"tenant_b","user_id":1001}]`)
	})
}

func TestTenantRestoreRewriterRewritesPublicUniqueKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(1000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		orders, err := rewriter.rewriteRows("tenant_order", json.RawMessage(`[{"id":"ord_1","tenant_id":"tenant_a","order_no":"ORD001"}]`))
		t.AssertNil(err)
		payments, err := rewriter.rewriteRows("tenant_payment", json.RawMessage(`[{"id":"pay_1","tenant_id":"tenant_a","order_id":"ord_1","provider":"mockpay","provider_trade_no":"trade_1","callback_id":"mockpay:trade_1"}]`))
		t.AssertNil(err)

		t.Assert(string(orders), `[{"id":"1001","order_no":"ORD001-tenant_b","tenant_id":"tenant_b"}]`)
		t.Assert(string(payments), `[{"callback_id":"mockpay:trade_1-tenant_b","id":"1002","order_id":"1001","provider":"mockpay","provider_trade_no":"trade_1-tenant_b","tenant_id":"tenant_b"}]`)
	})
}
