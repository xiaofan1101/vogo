package member

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 会员门户密码登录按账号限流，与短信、OAuth 登录一样防止撞库。
func TestPortalPasswordLoginIsRateLimitedPerAccountPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	// 这里只验证限流；同一 IP 失败多次后要求的图形验证码由 portal_login_captcha_pg_test 覆盖。
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", utility.GenID()%250)})
	input := &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("rate_member_%d", utility.GenID()), Password: "wrong"}
	for attempt := 1; attempt <= portalLoginAccountLimit; attempt++ {
		if _, err := Member().PortalLogin(ctx, input); err == nil || !strings.Contains(err.Error(), "账号或密码错误") {
			t.Fatalf("attempt %d must fail as a wrong password, got %v", attempt, err)
		}
	}
	if _, err := Member().PortalLogin(ctx, input); err == nil || !strings.Contains(err.Error(), "auth_rate_limited") {
		t.Fatalf("attempts beyond the account limit must be throttled, got %v", err)
	}
}
