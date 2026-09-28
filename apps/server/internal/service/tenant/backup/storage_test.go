package backup

import (
	"context"
	"testing"

	"vogo/internal/testutil/bizfixture"
)

func TestBackupStorageDoesNotBorrowUploadConfiguration(t *testing.T) {
	bizfixture.UseRetiredFileConfig(t)
	ctx := context.Background()
	if got := tenantBackupStorageConfig(ctx, "s3", "bucket", ""); got != "backup-bucket" {
		t.Fatalf("explicit backup bucket not used: %q", got)
	}
	if got := tenantBackupStorageConfig(ctx, "s3", "secretKey", ""); got != "" {
		t.Fatal("backup borrowed a credential from the upload namespace")
	}
}
