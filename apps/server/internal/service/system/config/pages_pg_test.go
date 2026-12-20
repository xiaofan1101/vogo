package config

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

func TestSecurityPagePermissionsAndHistoryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		svc := New()
		const key = "auth.rememberAccountEnabled"
		history := model.ConfigChangeListInput{Page: 1, PageSize: 20, Key: key}
		seen := map[string]string{}
		for _, page := range []string{LoginPolicyPage, AllowlistPage, BlocklistPage, NetworkPage, SystemPage} {
			settings, err := svc.PageSettings(ctx, page)
			if err != nil {
				return err
			}
			if len(settings) == 0 {
				t.Fatalf("missing settings on %s", page)
			}
			for _, item := range settings {
				if other, ok := seen[item.Key]; ok {
					t.Fatalf("setting %s visible on both %s and %s", item.Key, other, page)
				}
				seen[item.Key] = page
			}
		}
		for setting, want := range map[string]string{
			key: LoginPolicyPage, MemberAccessTokenExpireMinutesKey: LoginPolicyPage, AdminMfaRequiredKey: LoginPolicyPage,
			PasswordHistoryCountKey: LoginPolicyPage, AdminLoginCaptchaKey: LoginPolicyPage, AdminIPAllowlistKey: AllowlistPage,
			IPBlocklistKey: BlocklistPage, TrustedProxyCIDRsKey: NetworkPage, IdentityLDAPAllowedAddrsKey: NetworkPage,
			"tenant.defaultHomePath": SystemPage,
		} {
			if seen[setting] != want {
				t.Fatalf("setting %s on %q, want %s", setting, seen[setting], want)
			}
		}
		if err := svc.SavePage(ctx, LoginPolicyPage, model.ConfigUpdateInput{Values: map[string]string{key: "false"}}); err != nil {
			return err
		}
		changes, err := svc.PageChanges(ctx, LoginPolicyPage, history)
		if err != nil || len(changes.Items) == 0 {
			t.Fatalf("missing security history: %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:config:list", "system:config:edit", "security:ip-allowlist:list", "security:ip-allowlist:edit", "security:login-policy:list"}); err != nil {
			return err
		}
		for _, page := range []string{SystemPage, AllowlistPage} {
			changes, err = svc.PageChanges(ctx, page, history)
			if err != nil || changes.Total != 0 {
				t.Fatalf("history leaked via %s: %v", page, err)
			}
			if err := svc.SavePage(ctx, page, model.ConfigUpdateInput{Reset: []string{key}}); err == nil {
				t.Fatalf("reset crossed from %s", page)
			}
			if err := svc.SavePage(ctx, page, model.ConfigUpdateInput{Values: map[string]string{IPBlocklistKey: ""}}); err == nil {
				t.Fatalf("blocklist write via %s", page)
			}
		}
		if err := svc.SavePage(ctx, LoginPolicyPage, model.ConfigUpdateInput{Reset: []string{key}}); err == nil {
			t.Fatal("read-only user could reset policy")
		}
		if _, err := svc.PageSettings(ctx, BlocklistPage); err == nil {
			t.Fatal("allowlist reader can read blocklist")
		}
		if _, err := svc.PageChanges(ctx, NetworkPage, history); err == nil {
			t.Fatal("read restricted network changes")
		}
		if err := svc.SavePage(ctx, SystemPage, model.ConfigUpdateInput{Values: map[string]string{"upload.maxSizeMb": "20"}, Reset: []string{key}}); err == nil {
			t.Fatal("mixed batch was not rejected")
		}
		return nil
	})
	tenant := bizfixture.NewCommittedTenant(t)
	for _, page := range []string{BlocklistPage, NetworkPage} {
		if _, err := New().PageSettings(tenant.ActorContext(), page); err == nil {
			t.Fatalf("tenant accessed %s", page)
		}
	}
}
