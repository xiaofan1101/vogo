package user

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 同时进行的密码校验有上限：名额用完时等待一小段时间后拒绝，释放后可以继续使用。
func TestPasswordVerifySlotsRejectWhenAllAreBusy(t *testing.T) {
	slots := systemcredential.NewPasswordVerifySlots(1, 20*time.Millisecond)
	release, err := slots.Acquire(context.Background())
	if err != nil {
		t.Fatalf("the first verification must get a slot, got %v", err)
	}
	if _, err := slots.Acquire(context.Background()); err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a verification beyond the limit must be rejected after waiting, got %v", err)
	}
	release()
	again, err := slots.Acquire(context.Background())
	if err != nil {
		t.Fatalf("a released slot must be reusable, got %v", err)
	}
	again()
}

// 管理密码名额按租户计数：一个租户占满自己的名额后，其他租户仍能领取；释放后本租户可以继续使用。
func TestManagedPasswordSlotsKeepCapacityForOtherTenants(t *testing.T) {
	slots := systemcredential.NewTenantPasswordSlots(2, 1, 20*time.Millisecond)
	releaseA, err := slots.Acquire(context.Background(), "tenant_a")
	if err != nil {
		t.Fatalf("the first tenant must get a slot, got %v", err)
	}
	if _, err := slots.Acquire(context.Background(), "tenant_a"); err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a tenant beyond its own limit must be rejected after waiting, got %v", err)
	}
	releaseB, err := slots.Acquire(context.Background(), "tenant_b")
	if err != nil {
		t.Fatalf("another tenant must still get a slot, got %v", err)
	}
	releaseB()
	releaseA()
	again, err := slots.Acquire(context.Background(), "tenant_a")
	if err != nil {
		t.Fatalf("a released slot must be reusable, got %v", err)
	}
	again()
}

// 生产容量下单个租户永远占不满全站名额。
func TestManagedPasswordCapacityLeavesRoomForOtherTenants(t *testing.T) {
	if systemcredential.ManagedPasswordPerTenant < 1 || systemcredential.ManagedPasswordPerTenant >= systemcredential.ManagedPasswordTotal {
		t.Fatalf("per-tenant managed password slots must be at least one and below the total, got %d of %d", systemcredential.ManagedPasswordPerTenant, systemcredential.ManagedPasswordTotal)
	}
}

// 一次重置密码的账号数有上限，超出时在任何数据库操作之前拒绝。
func TestResetPasswordRejectsTooManyTargets(t *testing.T) {
	ids := make([]int64, resetPasswordMaxTargets+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 999999})
	if err := Default().ResetPassword(ctx, ids, "Too-Many-9274!", ""); err == nil || !strings.Contains(err.Error(), "一次最多重置") {
		t.Fatalf("resetting more than %d accounts at once must be rejected, got %v", resetPasswordMaxTargets, err)
	}
}

// 本地登录和修改密码都在开事务之前领取密码校验名额，名额用完时不再占用数据库连接和账号行锁。
func TestLocalLoginAndPasswordChangeWaitForAPasswordSlotPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	busy := systemcredential.NewPasswordVerifySlots(1, 10*time.Millisecond)
	release, err := busy.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	previous := systemcredential.LoginPasswordSlots
	systemcredential.LoginPasswordSlots = busy
	t.Cleanup(func() { systemcredential.LoginPasswordSlots = previous })

	username := fmt.Sprintf("slot_login_%d", snowflake.GenID())
	_, err = systemauth.New().Login(bizfixture.LoginContextFromIP(consts.DefaultTenantId), model.LoginInput{TenantID: consts.DefaultTenantId, Username: username, Password: "Slot-Check-9274!"})
	if err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a local login must wait for a password slot, got %v", err)
	}
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
		if err := Default().ChangePassword(ctx, "Old-Slot-9274!", "New-Slot-9274!"); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("changing the password must wait for a password slot, got %v", err)
		}
		return nil
	})
}
