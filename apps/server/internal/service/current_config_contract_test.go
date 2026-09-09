package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"vogo/internal/consts"
)

func useRetiredFileConfig(t *testing.T) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(`{"tenant":{"mode":"saas","defaultTenantId":"default","backup":{"s3":{"bucket":"backup-bucket"}}},"upload":{"driver":"retired-driver","s3":{"bucket":"upload-bucket","secretKey":"test-only"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

func TestBackupStorageDoesNotBorrowUploadConfiguration(t *testing.T) {
	useRetiredFileConfig(t)
	ctx := context.Background()
	if got := tenantBackupStorageConfig(ctx, "s3", "bucket", ""); got != "backup-bucket" {
		t.Fatalf("explicit backup bucket not used: %q", got)
	}
	if got := tenantBackupStorageConfig(ctx, "s3", "secretKey", ""); got != "" {
		t.Fatal("backup borrowed a credential from the upload namespace")
	}
}

func TestRuntimeConfigUsesTenantValuesOrDefaultPostgres(t *testing.T) {
	useRetiredFileConfig(t)
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		value, err := Config().RuntimeStringForTenantStrict(ctx, consts.DefaultTenantId, "missing.current.config", "local")
		if err != nil {
			return err
		}
		if value != "local" {
			return fmt.Errorf("missing runtime value read a retired file key")
		}
		value, err = attachmentConfigStringTx(ctx, tx, consts.DefaultTenantId, "missing.current.config", "local")
		if err != nil {
			return err
		}
		if value != "local" {
			return fmt.Errorf("attachment runtime value read a retired file key")
		}
		return nil
	})
}
