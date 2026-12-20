package system

import (
	"fmt"
	"strings"
	"testing"

	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemuser "vogo/internal/service/system/user"
	"vogo/utility/snowflake"
)

// 已登录账号再次核验当前密码（敏感操作前、修改密码、锁屏解锁共用一份计数）：只有密码或动态码错了才占次数，
// 核验成功的不占；错满上限后，即使输对也被拦下，提示「验证尝试过于频繁」，不是「登录尝试」。
func TestOnlyFailedVerificationsCountTowardTheLimitPostgres(t *testing.T) {
	requirePostgres(t)
	const password = "Verify-Pass-6612!"
	account := newMfaTestAccount(t, password)
	ctx := bizctx.WithValues(account.session, bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%250)})

	for attempt := 0; attempt < systemcredential.CurrentPasswordAccountLimit+3; attempt++ {
		if err := systemcredential.VerifyCurrentAdmin(ctx, password, ""); err != nil {
			t.Fatalf("successful verification %d must not be throttled, got %v", attempt, err)
		}
	}
	if err := systemauth.New().UnlockScreen(ctx, password); err != nil {
		t.Fatalf("a successful unlock must not be throttled either, got %v", err)
	}
	for attempt := 0; attempt < systemcredential.CurrentPasswordAccountLimit; attempt++ {
		if err := systemcredential.VerifyCurrentAdmin(ctx, fmt.Sprintf("Wrong-Guess-%d!", attempt), ""); err == nil || !strings.Contains(err.Error(), "当前密码不正确") {
			t.Fatalf("wrong guess %d must fail as a wrong password, got %v", attempt, err)
		}
	}
	if err := systemcredential.VerifyCurrentAdmin(ctx, password, ""); err == nil || !strings.Contains(err.Error(), "验证尝试过于频繁") {
		t.Fatalf("after the limit of wrong guesses even the right password must be throttled as too many verifications, got %v", err)
	}
}

// 两步验证的自助操作（开启、重新生成恢复码）同样只有动态码错了才占次数。
func TestOnlyWrongCodesCountTowardTheAccountMfaLimitPostgres(t *testing.T) {
	requirePostgres(t)
	account := newMfaTestAccount(t, "Mfa-Rate-Pass-7731!")
	account.session = bizctx.WithValues(account.session, bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%250)})
	secret, _, step := enableAccountMfa(t, account)
	if _, err := systemuser.NewAccountMfaService().RegenerateRecoveryCodes(account.session, accountmfa.CodeAt(secret, step+1)); err != nil {
		t.Fatalf("regenerating recovery codes with a fresh code must work, got %v", err)
	}

	for attempt := 0; attempt < systemcredential.CurrentPasswordAccountLimit; attempt++ {
		if _, err := systemuser.NewAccountMfaService().RegenerateRecoveryCodes(account.session, accountmfa.CodeAt(secret, step-5)); err == nil || !strings.Contains(err.Error(), "动态码不正确") {
			t.Fatalf("wrong code %d must fail as a wrong code (successful codes must not use up the limit), got %v", attempt, err)
		}
	}
	if _, err := systemuser.NewAccountMfaService().RegenerateRecoveryCodes(account.session, accountmfa.CodeAt(secret, step+2)); err == nil || !strings.Contains(err.Error(), "验证尝试过于频繁") {
		t.Fatalf("after the limit of wrong codes the next attempt must be throttled, got %v", err)
	}
}
