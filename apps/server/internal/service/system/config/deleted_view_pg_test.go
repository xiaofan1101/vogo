package config

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

func TestDeletedViewModePermissionsPostgres(t *testing.T) {
	const key = DeletedDataViewModeKey
	cfg := New()
	check := func(ctx context.Context, visible bool, want string) {
		t.Helper()
		settings, err := cfg.settings(ctx, SystemPage)
		if err != nil {
			t.Fatal(err)
		}
		item, ok := settingByKey(t, settings, key)
		if ok != visible || (visible && (item.Value != want || item.DefaultValue != "right" || len(item.Options) != 3)) {
			t.Fatalf("expected visible=%t mode=%q, got %+v", visible, want, item)
		}
	}
	save := func(value string) model.ConfigUpdateInput {
		return model.ConfigUpdateInput{Values: map[string]string{key: value}}
	}
	reset := model.ConfigUpdateInput{Reset: []string{key}}
	deny := func(ctx context.Context) {
		t.Helper()
		check(ctx, false, "")
		for _, in := range []model.ConfigUpdateInput{
			{Values: map[string]string{key: "inline", "upload.maxSizeMb": "20"}}, reset,
		} {
			if err := cfg.UpdateSettings(ctx, in); gerror.Code(err).Code() != consts.CodeNoPermission {
				t.Fatalf("expected forbidden for save/reset, got %v", err)
			}
		}
		changes, err := cfg.changes(ctx, SystemPage, model.ConfigChangeListInput{Page: 1, PageSize: 10, Key: key})
		if err != nil || changes.Total != 0 {
			t.Fatalf("hidden setting in history: %+v err=%v", changes, err)
		}
	}
	tenant := bizfixture.NewCommittedTenant(t)
	deny(tenant.ActorContext())
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		check(ctx, true, "right")
		history := model.ConfigChangeListInput{Page: 1, PageSize: 10, Key: key}
		before, err := cfg.changes(ctx, SystemPage, history)
		if err != nil {
			return err
		}
		if err := cfg.UpdateSettings(ctx, save("unknown")); err == nil {
			t.Fatal("accepted invalid mode")
		}
		if err := cfg.UpdateSettings(ctx, save("bottom")); err != nil {
			return err
		}
		adminRole, err := bizfixture.BuiltinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		user, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, adminRole)
		if err != nil {
			return err
		}
		admin := bizctx.WithValues(ctx, bizctx.Values{UserID: user})
		check(admin, true, "bottom")
		if err := cfg.UpdateSettings(admin, save("inline")); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:config:list", "system:config:edit"}); err != nil {
			return err
		}
		deny(ctx)
		check(admin, true, "inline")
		changes, err := cfg.changes(admin, SystemPage, history)
		if err != nil || changes.Total != before.Total+2 {
			t.Fatalf("expected two audited updates, got %+v err=%v", changes, err)
		}
		if err := cfg.UpdateSettings(admin, reset); err != nil {
			return err
		}
		check(admin, true, "right")
		if err := bizfixture.SetRoleValidity(ctx, tx, adminRole, nil, bizfixture.HoursFromNow(-1)); err != nil {
			return err
		}
		deny(admin)
		return nil
	})
}

// 保存接口自己提交事务。本机下次打开时应读到新值，重置也应同步刷新快照。
func TestDeletedViewModeAfterCommitPostgres(t *testing.T) {
	tenant := bizfixture.NewCommittedTenant(t)
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	cfg := New()
	reset := model.ConfigUpdateInput{Reset: []string{DeletedDataViewModeKey}}
	t.Cleanup(func() {
		if err := cfg.UpdateSettings(platform, reset); err != nil {
			t.Errorf("reset platform view mode: %v", err)
		}
	})
	if err := cfg.UpdateSettings(platform, model.ConfigUpdateInput{Values: map[string]string{DeletedDataViewModeKey: "bottom"}}); err != nil {
		t.Fatal(err)
	}
	got, err := cfg.RuntimeStringStrict(tenant.ActorContext(), DeletedDataViewModeKey, "")
	if err != nil || got != "bottom" || cfg.DeletedDataViewMode() != got {
		t.Fatalf("tenant mode=%q platform mode=%q err=%v", got, cfg.DeletedDataViewMode(), err)
	}
	if err := cfg.UpdateSettings(platform, reset); err != nil || cfg.DeletedDataViewMode() != "right" {
		t.Fatalf("reset mode=%q err=%v", cfg.DeletedDataViewMode(), err)
	}
}
