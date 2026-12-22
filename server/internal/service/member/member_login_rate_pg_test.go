package member

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 会员门户密码登录按账号限流，与短信、OAuth 登录一样防止撞库。
func TestPortalPasswordLoginIsRateLimitedPerAccountPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	// 这里只验证按账号的限流：它不分 IP，每次换一个 IP，就不会先碰到按「IP + 账号」计的失败锁定
	// （由 portal_login_lock_pg_test 覆盖）；同一 IP 失败多次后要求的图形验证码由 portal_login_captcha_pg_test 覆盖。
	skipPortalLoginCaptcha(t)
	clientFor := func() context.Context {
		id := snowflake.GenID()
		return bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.%d.%d", id%250, id/250%250)})
	}
	input := &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("rate_member_%d", snowflake.GenID()), Password: "wrong"}
	for attempt := 1; attempt <= portalLoginAccountLimit; attempt++ {
		if _, err := NewMemberService().PortalLogin(clientFor(), input); err == nil || !strings.Contains(err.Error(), "账号或密码错误") {
			t.Fatalf("attempt %d must fail as a wrong password, got %v", attempt, err)
		}
	}
	if _, err := NewMemberService().PortalLogin(clientFor(), input); err == nil || !hasErrorKey(err, "member_auth.auth_rate_limited") {
		t.Fatalf("attempts beyond the account limit must be throttled, got %v", err)
	}
}
