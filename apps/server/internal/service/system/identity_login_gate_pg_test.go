package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/directory"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// toFullwidth 把 ASCII 字母数字换成全角写法；目录按宽松规则匹配时它与半角是同一个账号。
func toFullwidth(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r > ' ' && r < 0x7f {
			r += 0xFEE0
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// 同一目录账号换全角、大小写写法不能各有一份失败计数：锁定后换写法照样被拒绝。
func TestIdentityPasswordLoginLockCoversEquivalentSpellingsPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("h", 32))
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := utility.GenID()
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
		sourceID, err := insertGuardLDAPSource(ctx, tx)
		if err != nil {
			return err
		}
		username := fmt.Sprintf("ldap_variant_%d", id)
		for attempt := 0; attempt < 5; attempt++ {
			if _, err := IdentitySource().PasswordLogin(ctx, sourceID, username, ""); err == nil || !strings.Contains(err.Error(), "企业账号验证失败") {
				return fmt.Errorf("attempt %d must fail as a credential error, got %v", attempt, err)
			}
		}
		if _, err := IdentitySource().PasswordLogin(ctx, sourceID, toFullwidth(strings.ToUpper(username)), ""); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
			return fmt.Errorf("a fullwidth spelling of a locked account must be rejected by the same lock, got %v", err)
		}
		return nil
	})
}

// 带控制字符、格式字符的用户名不交给目录：目录可能忽略这些字符匹配到同一账号，计数却按另一个字符串算。
func TestIdentityPasswordLoginRejectsInvisibleCharactersPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("h", 32))
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := utility.GenID()
		ip := fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
		sourceID, err := insertGuardLDAPSource(ctx, tx)
		if err != nil {
			return err
		}
		for _, username := range []string{fmt.Sprintf("ldap​_%d", id), fmt.Sprintf("ldap\x01_%d", id), fmt.Sprintf("ldap‮_%d", id)} {
			// 目录地址不可达：交给目录就会提示“暂时不可用”，在本地拒绝时提示凭据错误。
			if _, err := IdentitySource().PasswordLogin(ctx, sourceID, username, "Guess-9274!"); err == nil || !strings.Contains(err.Error(), "企业账号验证失败") {
				return fmt.Errorf("username %q must be rejected before asking the directory, got %v", username, err)
			}
		}
		outages, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{TenantId: consts.DefaultTenantId, Ip: ip, Msg: identityUnavailableMessage}).Count()
		if err != nil {
			return err
		}
		if outages != 0 {
			return fmt.Errorf("rejected usernames must never reach the directory, got %d outage records", outages)
		}
		return nil
	})
}

// 失败记录是失败锁定的计数依据：写不进登录日志时不能当作普通的凭据错误返回，否则失败永远不会累计。
func TestIdentityPasswordLoginFailsWhenTheFailureCannotBeRecordedPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("h", 32))
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		sourceID, err := insertGuardLDAPSource(ctx, tx)
		if err != nil {
			return err
		}
		// 登录日志的 ip 列最长 64 个字符，超长的来源地址让失败记录写入失败。
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: strings.Repeat("9", 80)})
		_, err = IdentitySource().PasswordLogin(ctx, sourceID, fmt.Sprintf("ldap_record_%d", utility.GenID()), "")
		if err == nil || strings.Contains(err.Error(), "企业账号验证失败") {
			return fmt.Errorf("a failure that cannot be recorded must not look like an ordinary credential error, got %v", err)
		}
		return nil
	})
}

// 目录找到账号条目后、校验密码之前再按条目检查：失败锁定按条目登录名统计，限流按“身份源 + 稳定标识”计数，
// 输入写法不同但落到同一条目的尝试共用同一份计数。
func TestIdentityEntryGateCountsByDirectoryEntryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := utility.GenID()
		ip := fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
		canonical := fmt.Sprintf("entry_%d", id)
		for range 5 {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: utility.GenID(), TenantId: consts.DefaultTenantId, Username: canonical, Ip: ip, Status: 2, Msg: identityLoginFailureMessage, LoginTime: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		entry := directory.User{ID: fmt.Sprintf("guid-%d", id), Username: strings.ToUpper(canonical)}
		if err := identityEntryLoginGate(ctx, utility.GenID(), "another-spelling", entry); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
			return fmt.Errorf("an entry whose login name is locked must be rejected whatever was typed, got %v", err)
		}

		source := utility.GenID()
		fresh := directory.User{ID: fmt.Sprintf("guid-fresh-%d", id), Username: fmt.Sprintf("fresh_%d", id)}
		for attempt := 0; attempt < identityLoginAccountLimit; attempt++ {
			if err := identityEntryLoginGate(ctx, source, fresh.Username, fresh); err != nil {
				return fmt.Errorf("attempt %d within the entry limit must pass, got %v", attempt, err)
			}
		}
		if err := identityEntryLoginGate(ctx, source, "yet-another-spelling", fresh); err == nil || !strings.Contains(err.Error(), "频繁") {
			return fmt.Errorf("attempts on one directory entry must share one rate limit, got %v", err)
		}
		return nil
	})
}
