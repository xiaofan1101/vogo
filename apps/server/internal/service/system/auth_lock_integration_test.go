package system

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestAdminLoginLockLifecyclePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL lock tests")
	}

	tenantID := consts.DefaultTenantId
	userID := utility.GenID()
	username := fmt.Sprintf("lock_lifecycle_%d", userID)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{
		TenantID: tenantID,
		UserID:   1,
		Username: "admin",
	})
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(txCtx).TX(tx).Data(do.AdminUser{
			Id:       userID,
			TenantId: tenantID,
			Username: username,
			Password: "$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC",
			RealName: "Lock lifecycle test",
			Status:   consts.StatusEnabled,
		}).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2", tenantID, username); err != nil {
			t.Errorf("cleanup login logs: %v", err)
		}
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type=$2 AND principal_id=$3", tenantID, sessionPrincipalAdmin, userID); err != nil {
			t.Errorf("cleanup session version: %v", err)
		}
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.admin_user WHERE tenant_id=$1 AND id=$2", tenantID, userID); err != nil {
			t.Errorf("cleanup admin user: %v", err)
		}
	})

	manualLockUntil := gtime.Now().Add(time.Hour)
	if err := User().Lock(ctx, userID, manualLockUntil); err != nil {
		t.Fatal(err)
	}
	lockedUntil := loadAdminUserLockedUntil(t, ctx, tenantID, userID)
	if !adminUserLockedAt(time.Now(), lockedUntil) {
		t.Fatalf("manual lock must set a future locked_until, got %v", lockedUntil)
	}
	if version := loadAdminSessionVersion(t, ctx, tenantID, userID); version < 2 {
		t.Fatalf("manual lock must advance the authoritative session version, got %d", version)
	}
	if err := User().Unlock(ctx, userID); err != nil {
		t.Fatal(err)
	}

	maxAttempts := systemconfig.Config().RuntimeIntForTenant(ctx, tenantID, "security.login.maxFailedAttempts", 5)
	if maxAttempts < 2 {
		t.Fatalf("integration test requires security.login.maxFailedAttempts >= 2, got %d", maxAttempts)
	}
	for range maxAttempts {
		if err := Auth().recordFailedLoginAndLock(ctx, tenantID, username, userID); err != nil {
			t.Fatal(err)
		}
	}

	lockedUntil = loadAdminUserLockedUntil(t, ctx, tenantID, userID)
	if !adminUserLockedAt(time.Now(), lockedUntil) {
		t.Fatalf("user must be locked after %d failures, locked_until=%v", maxAttempts, lockedUntil)
	}

	if err := User().Unlock(ctx, userID); err != nil {
		t.Fatal(err)
	}
	lockedUntil = loadAdminUserLockedUntil(t, ctx, tenantID, userID)
	if adminUserLockedAt(time.Now(), lockedUntil) {
		t.Fatalf("user must be unlocked, locked_until=%v", lockedUntil)
	}

	if err := Auth().recordFailedLoginAndLock(ctx, tenantID, username, userID); err != nil {
		t.Fatal(err)
	}
	lockedUntil = loadAdminUserLockedUntil(t, ctx, tenantID, userID)
	if adminUserLockedAt(time.Now(), lockedUntil) {
		t.Fatal("one failure after a manual unlock must not reuse failures from before the unlock")
	}
}

func loadAdminSessionVersion(t *testing.T, ctx context.Context, tenantID string, userID int64) int64 {
	t.Helper()
	var version int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var err error
		version, err = CurrentSessionVersionTx(txCtx, tx, tenantID, sessionPrincipalAdmin, userID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return version
}

func loadAdminUserLockedUntil(t *testing.T, ctx context.Context, tenantID string, userID int64) *gtime.Time {
	t.Helper()
	var row struct {
		LockedUntil *gtime.Time `json:"locked_until"`
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return dao.AdminUser.Ctx(txCtx).TX(tx).
			Fields("locked_until").
			Where(do.AdminUser{TenantId: tenantID, Id: userID}).
			Scan(&row)
	}); err != nil {
		t.Fatal(err)
	}
	return row.LockedUntil
}
