package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 同时进行的密码校验有上限：名额用完时等待一小段时间后拒绝，释放后可以继续使用。
func TestPasswordVerifySlotsRejectWhenAllAreBusy(t *testing.T) {
	slots := newPasswordVerifySlots(1, 20*time.Millisecond)
	release, err := slots.acquire(context.Background())
	if err != nil {
		t.Fatalf("the first verification must get a slot, got %v", err)
	}
	if _, err := slots.acquire(context.Background()); err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a verification beyond the limit must be rejected after waiting, got %v", err)
	}
	release()
	again, err := slots.acquire(context.Background())
	if err != nil {
		t.Fatalf("a released slot must be reusable, got %v", err)
	}
	again()
}

// 本地登录和修改密码都在开事务之前领取密码校验名额，名额用完时不再占用数据库连接和账号行锁。
func TestLocalLoginAndPasswordChangeWaitForAPasswordSlotPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	busy := newPasswordVerifySlots(1, 10*time.Millisecond)
	release, err := busy.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	previous := loginPasswordSlots
	loginPasswordSlots = busy
	t.Cleanup(func() { loginPasswordSlots = previous })

	username := fmt.Sprintf("slot_login_%d", utility.GenID())
	_, err = Auth().Login(loginContextFromIP(consts.DefaultTenantId), model.LoginInput{TenantID: consts.DefaultTenantId, Username: username, Password: "Slot-Check-9274!"})
	if err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a local login must wait for a password slot, got %v", err)
	}
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := utility.GenID()
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
		if err := User().ChangePassword(ctx, "Old-Slot-9274!", "New-Slot-9274!"); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("changing the password must wait for a password slot, got %v", err)
		}
		return nil
	})
}
