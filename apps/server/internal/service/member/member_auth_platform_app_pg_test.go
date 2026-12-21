package member

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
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

// 编辑租户草稿时重新检查平台应用和针对本租户的授权。应用被停用、授权未授予或已被收回时不能保存。
func TestMemberPlatformProviderUpdateRequiresActiveGrantPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		svc := NewMemberAuthService()
		app := model.MemberAuthConfigCreateInput{Provider: "github", Name: "shared github", ClientID: fmt.Sprintf("grant-%d", f.Actor), ClientSecret: "fixture-secret", Status: 1}
		appID, err := svc.ConfigCreate(ctx, app, true)
		if err != nil {
			return err
		}
		id, err := svc.ConfigCreate(ctx, model.MemberAuthConfigCreateInput{Provider: app.Provider, Mode: "disabled", Status: 2}, false)
		if err != nil {
			return err
		}
		edit := model.MemberAuthConfigUpdateInput{ID: id, MemberAuthConfigCreateInput: model.MemberAuthConfigCreateInput{
			Provider: app.Provider, Mode: "platform", PlatformAppID: appID, Status: 1, Version: 1, MigrationDays: 7,
		}}
		reject := func(reason string) {
			t.Helper()
			if _, err := svc.ConfigUpdate(ctx, edit, false); !hasErrorKey(err, "member_auth.provider_unavailable") {
				t.Fatalf("%s: expected an unavailable provider, got %v", reason, err)
			}
		}
		reject("missing grant")
		if err = svc.GrantApp(ctx, appID, "default", true); err != nil {
			return err
		}
		change := model.MemberAuthConfigUpdateInput{ID: appID, MemberAuthConfigCreateInput: app}
		change.Version, change.Status = 1, 2
		if _, err = svc.ConfigUpdate(ctx, change, true); err != nil {
			return err
		}
		reject("disabled application with a valid grant")
		change.Version, change.Status = 2, 1
		if _, err = svc.ConfigUpdate(ctx, change, true); err != nil {
			return err
		}
		if _, err = svc.ConfigUpdate(ctx, edit, false); err != nil {
			return err
		}
		p, err := memberProviderTx(ctx, tx, "default", id, true, false)
		if err != nil {
			return err
		}
		if p.App.Id != appID || p.Row.ClientId != app.ClientID || p.Row.Version != 2 || p.Row.CredentialsCipher != "" {
			t.Fatal("the tenant must reference the authorized app without copying its credentials")
		}
		if err = svc.GrantApp(ctx, appID, "default", false); err != nil {
			return err
		}
		// 撤销授权会推进租户配置版本，使用新版本以排除旧版本冲突导致的拒绝。
		edit.Version, edit.AllowRegistration = p.Row.Version+1, true
		reject("withdrawn grant")
		var saved entity.TenantMemberOauthProvider
		if err = dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: "default", Id: id}).
			Fields("version,allow_registration").Scan(&saved); err != nil {
			return err
		}
		if saved.Version != edit.Version || saved.AllowRegistration {
			t.Fatal("an unauthorized edit changed the saved provider")
		}
		return nil
	})
}

// 更新只作用于已有记录。创建时即使生成的编号冲突，也不允许覆盖原有应用。
func TestPlatformMemberOAuthAppCreateAndUpdateAreDistinctPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		svc := NewMemberAuthService()
		in := model.MemberAuthConfigCreateInput{Provider: "github", Name: "original", ClientID: fmt.Sprintf("new-%d", f.Actor), ClientSecret: "fixture-secret", Status: 1}
		missing := model.MemberAuthConfigUpdateInput{ID: snowflake.GenID(), MemberAuthConfigCreateInput: in}
		missing.Version = 1
		if _, err := svc.ConfigUpdate(ctx, missing, true); !hasErrorKey(err, "member_auth.config_changed") {
			t.Fatalf("expected a missing app to reject updates, got %v", err)
		}
		count, err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: missing.ID}).Count()
		if err != nil || count != 0 {
			t.Fatalf("an update inserted a missing application: count=%d err=%v", count, err)
		}
		id, err := svc.ConfigCreate(ctx, in, true)
		if err != nil {
			return err
		}
		duplicate := in
		duplicate.Name, duplicate.ClientSecret = "replacement", "replacement-secret"
		// 通过保存点隔离预期的主键冲突，之后仍能在原事务中检查原应用。
		err = tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			return svc.createPlatformAppTx(ctx, tx, id, duplicate)
		})
		var conflict *pq.Error
		if !errors.As(err, &conflict) || conflict.Code != "23505" {
			t.Fatal("a duplicate application ID must be rejected by the unique constraint")
		}
		var row entity.PlatformMemberOauthApp
		if err = pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id}).Fields(memberAppFields).Scan(&row); err != nil {
			return err
		}
		var saved memberoauth.Config
		if err = memberOpen(ctx, "platform", id, "app", row.CredentialsCipher, &saved); err != nil {
			return err
		}
		if row.Version != 1 || row.Name != in.Name || saved.ClientSecret != in.ClientSecret {
			t.Fatal("a duplicate create changed the original application")
		}
		return nil
	})
}
