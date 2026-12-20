package user

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

func TestUserPreferencesFollowTheAccountPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	updatedAt := func() string {
		t.Helper()
		value, err := g.DB().GetValue(context.Background(), "SELECT updated_at::text FROM shared.admin_user WHERE id=$1", actor)
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}

	saved, err := Default().GetPreferences(ctx)
	if err != nil || saved != nil {
		t.Fatalf("an account that never saved preferences must report none, got %v, %v", saved, err)
	}

	before := updatedAt()
	want := map[string]any{"theme": map[string]any{"mode": "dark"}, "app": map[string]any{"layout": "header-nav"}}
	if err := Default().UpdatePreferences(ctx, want); err != nil {
		t.Fatal(err)
	}
	if saved, err = Default().GetPreferences(ctx); err != nil {
		t.Fatal(err)
	}
	theme, _ := saved["theme"].(map[string]any)
	app, _ := saved["app"].(map[string]any)
	if theme["mode"] != "dark" || app["layout"] != "header-nav" {
		t.Fatalf("saved preferences must be returned as they were saved, got %v", saved)
	}
	if after := updatedAt(); after != before {
		t.Fatalf("saving preferences must not touch the user's modification time: %s -> %s", before, after)
	}

	if err := Default().UpdatePreferences(ctx, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if saved, err = Default().GetPreferences(ctx); err != nil || saved != nil {
		t.Fatalf("saving nothing must restore the defaults, got %v, %v", saved, err)
	}
}
