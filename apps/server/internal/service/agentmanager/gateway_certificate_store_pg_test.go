package agentmanager

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/pgtest"
)

// 网关证书存在平台租户系统配置的内部键里：保存后能读回，再次保存覆盖同一行。
func TestGatewayCertificateRecordIsStoredInPlatformSystemConfigPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	removeRecord := func() {
		if err := withGatewayCertificateTx(ctx, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.SysConfig.Ctx(ctx).TX(tx).Unscoped().Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: gatewayCertificateConfigKey}).Delete()
			return err
		}); err != nil {
			t.Errorf("cleanup gateway certificate record: %v", err)
		}
	}
	removeRecord()
	t.Cleanup(removeRecord)

	if _, found, err := loadGatewayCertificateRecord(ctx); err != nil || found {
		t.Fatalf("no record yet: found=%v err=%v", found, err)
	}
	first := gatewayCertificateRecord{Version: 1, CertificatePEM: "cert-1", Fingerprint: "fp-1", Subject: "agent-gateway"}
	if err := storeGatewayCertificateRecord(ctx, first, 7); err != nil {
		t.Fatal(err)
	}
	if got, found, err := loadGatewayCertificateRecord(ctx); err != nil || !found || got != first {
		t.Fatalf("stored record = %+v found=%v err=%v, want %+v", got, found, err, first)
	}
	second := first
	second.CertificatePEM, second.Fingerprint = "cert-2", "fp-2"
	if err := storeGatewayCertificateRecord(ctx, second, 7); err != nil {
		t.Fatal(err)
	}
	if got, _, err := loadGatewayCertificateRecord(ctx); err != nil || got != second {
		t.Fatalf("after replacement = %+v err=%v, want %+v", got, err, second)
	}
	var rows int
	if err := withGatewayCertificateTx(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		rows, err = dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: gatewayCertificateConfigKey}).Count()
		return err
	}); err != nil || rows != 1 {
		t.Fatalf("gateway certificate must be a single platform config row, got %d (%v)", rows, err)
	}
}
