package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
)

// availableAppName 返回租户可用的平台应用里 appID 的名称；不在列表里时 listed 为 false。
func availableAppName(ctx context.Context, appID int64) (name string, listed bool, err error) {
	items, err := NewMemberAuthService().AvailableApps(ctx)
	if err != nil {
		return "", false, err
	}
	for _, item := range items {
		if item.ID == appID {
			return item.Name, true, nil
		}
	}
	return "", false, nil
}

// 平台编辑已有的公共登录应用（不换 client_id）：只改名称、不重填密钥时沿用原来的密钥，版本加 1，身份命名空间不变；
// 拿旧版本号再保存被拒绝。租户只在被授权期间能在「可用的平台应用」里看到它，看到的是改后的名称。
func TestPlatformMemberOAuthAppEditAndTenantAvailabilityPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		in := model.MemberAuthConfigCreateInput{Provider: "github", Name: "shared github", ClientID: fmt.Sprintf("platform-%d", f.Actor), ClientSecret: "first-secret", Status: 1}
		appID, err := NewMemberAuthService().ConfigCreate(ctx, in, true)
		if err != nil {
			return err
		}
		if _, listed, err := availableAppName(ctx, appID); err != nil || listed {
			t.Fatalf("an application not granted to the tenant must not be offered (listed=%v): %v", listed, err)
		}
		if err = NewMemberAuthService().GrantApp(ctx, appID, "default", true); err != nil {
			return err
		}
		var before entity.PlatformMemberOauthApp
		if err = pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID}).Fields(memberAppFields).Scan(&before); err != nil {
			return err
		}

		edit := model.MemberAuthConfigUpdateInput{MemberAuthConfigCreateInput: in}
		edit.ID, edit.Version, edit.Name, edit.ClientSecret = appID, 1, "renamed github", ""
		if _, err = NewMemberAuthService().ConfigUpdate(ctx, edit, true); err != nil {
			return err
		}
		var after entity.PlatformMemberOauthApp
		if err = pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID}).Fields(memberAppFields).Scan(&after); err != nil {
			return err
		}
		var cfg memberoauth.Config
		if err = memberOpen(ctx, "platform", appID, "app", after.CredentialsCipher, &cfg); err != nil {
			return err
		}
		if after.Name != "renamed github" || after.Version != 2 || after.SecurityVersion != before.SecurityVersion || after.IdentityNamespace != before.IdentityNamespace {
			t.Fatalf("edited application: name=%s version=%d security=%d namespace kept=%v", after.Name, after.Version, after.SecurityVersion, after.IdentityNamespace == before.IdentityNamespace)
		}
		if cfg.ClientID != in.ClientID || cfg.ClientSecret != "first-secret" {
			t.Fatal("editing without re-entering the secret must keep the saved client credentials")
		}
		if _, err = NewMemberAuthService().ConfigUpdate(ctx, edit, true); !hasErrorKey(err, "member_auth.config_changed") {
			t.Fatalf("saving over a newer version was accepted: %v", err)
		}
		if name, listed, err := availableAppName(ctx, appID); err != nil || !listed || name != "renamed github" {
			t.Fatalf("the granted tenant must see the edited application, got %q listed=%v: %v", name, listed, err)
		}
		if err = NewMemberAuthService().GrantApp(ctx, appID, "default", false); err != nil {
			return err
		}
		if _, listed, err := availableAppName(ctx, appID); err != nil || listed {
			t.Fatalf("a withdrawn application must no longer be offered (listed=%v): %v", listed, err)
		}
		return nil
	})
}
