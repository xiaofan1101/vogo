package member

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// exhaustPasswordSlots 占满一个密码名额池，返回归还全部名额的函数。
func exhaustPasswordSlots(t *testing.T, acquire func(context.Context) (func(), error)) func() {
	t.Helper()
	var releases []func()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		release, err := acquire(ctx)
		cancel()
		if err != nil {
			break
		}
		releases = append(releases, release)
		if len(releases) > 4096 {
			t.Fatal("password slots never ran out")
		}
	}
	return func() {
		for _, release := range releases {
			release()
		}
	}
}

// 管理员新建、重置会员密码在领取本租户管理操作的密码名额之后才哈希；名额占满时直接拒绝。
// 目标会员不存在时在领取名额之前拒绝，名额占满也不影响这个检查。
func TestMemberManagedPasswordHashingWaitsForASlotPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("slot_member_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Slot-9274!", Status: consts.StatusEnabled}); err != nil {
			return fmt.Errorf("creating a member with free password slots must succeed, got %v", err)
		}
		memberId, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Value("id")
		if err != nil || memberId.Int64() == 0 {
			return fmt.Errorf("the created member must exist, id=%v err=%v", memberId, err)
		}
		releaseAll := exhaustPasswordSlots(t, func(ctx context.Context) (func(), error) {
			return systemcredential.AcquireManagedPasswordSlot(ctx, consts.DefaultTenantId)
		})
		defer releaseAll()
		if err := NewMemberService().ResetPassword(ctx, snowflake.GenID(), "Member-Slot-9274!"); err == nil || !strings.Contains(err.Error(), "会员不存在") {
			return fmt.Errorf("resetting a member that does not exist must be rejected before waiting for a slot, got %v", err)
		}
		short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if err := NewMemberService().ResetPassword(short, memberId.Int64(), "Member-Slot-9274!"); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("resetting a member password must wait for a managed password slot, got %v", err)
		}
		short, cancel = context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		create := &model.MemberCreateInput{Username: fmt.Sprintf("slot_member_%d", snowflake.GenID()), Password: "Member-Slot-9274!", Status: consts.StatusEnabled}
		if err := NewMemberService().Create(short, create); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("creating a member must wait for a managed password slot, got %v", err)
		}
		return nil
	})
}

// 会员门户注册不需要登录、每次都要做 bcrypt：按 IP 限流，限流在哈希之前；哈希前领取会员门户的密码名额。
func TestPortalRegisterIsRateLimitedAndWaitsForASlotPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	id := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.%d.%d", id%250, id/250%250)})
	// 准备协议版本要查询数据库，避免把夹具耗时算进等待密码名额的时限。
	register := agreedPortalRegisterInput(t, ctx, model.MemberPortalRegisterInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("slot_portal_%d", id), Password: "Portal-Slot-9274!"})
	releaseAll := exhaustPasswordSlots(t, systemcredential.AcquireMemberPortalPasswordSlot)
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	err := NewMemberService().PortalRegister(short, register)
	releaseAll()
	if err == nil || !strings.Contains(err.Error(), "请求较多") {
		t.Fatalf("a portal registration must wait for a member password slot, got %v", err)
	}
	invalid := &model.MemberPortalRegisterInput{TenantId: consts.DefaultTenantId, Username: " ", Password: "Portal-Slot-9274!"}
	for attempt := 2; attempt <= portalRegisterIPLimit; attempt++ {
		if err := NewMemberService().PortalRegister(ctx, invalid); err == nil || strings.Contains(err.Error(), "auth_rate_limited") {
			t.Fatalf("attempt %d within the IP limit must reach input validation, got %v", attempt, err)
		}
	}
	if err := NewMemberService().PortalRegister(ctx, invalid); err == nil || !hasErrorKey(err, "member_auth.auth_rate_limited") {
		t.Fatalf("registrations beyond the IP limit must be throttled before hashing, got %v", err)
	}
}
