package gallery

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// stubGallerySigning 让图片地址只依赖附件 ID，测试不依赖真实存储。
func stubGallerySigning(t *testing.T) {
	t.Helper()
	original := signGalleryAttachments
	signGalleryAttachments = func(_ context.Context, tenant string, ids []int64) (map[int64]*model.AttachmentSignURLOutput, error) {
		out := make(map[int64]*model.AttachmentSignURLOutput, len(ids))
		for _, id := range ids {
			out[id] = &model.AttachmentSignURLOutput{URL: fmt.Sprintf("https://img.test/%s/%d", tenant, id), ExpiresAt: 1}
		}
		return out, nil
	}
	t.Cleanup(func() { signGalleryAttachments = original })
}

// insertGalleryImage 直接写入一张已提交的图库图片，测试结束时删除。
func insertGalleryImage(t *testing.T, tenant, name string, status, sort int) int64 {
	t.Helper()
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_gallery_image (id, tenant_id, name, attachment_id, status, sort)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, tenant, name, snowflake.GenID(), status, sort); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_gallery_image WHERE id=$1", id)
	})
	return id
}

// setTenantLockScreenConfig 写入租户自己的锁屏配置，测试结束时删除。
func setTenantLockScreenConfig(t *testing.T, tenant string, values map[string]string) {
	t.Helper()
	for key, value := range values {
		if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status)
			VALUES ($1, $2, 'lockScreen', $3, $3, $4, 'string', 1)`, snowflake.GenID(), tenant, key, value); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1 AND group_name='lockScreen'", tenant)
	})
}

func galleryIDs(items []model.GalleryItem) []int64 {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	return ids
}

// 租户看到并能管理自己的图片；平台内置图片只读、只列出启用的，也不展示平台的操作人。
func TestGalleryTenantManagesOwnImagesAndOnlyViewsPlatformImagesPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	own := insertGalleryImage(t, tenant, "本租户图片", 1, 0)
	platformEnabled := insertGalleryImage(t, consts.DefaultTenantId, "平台图片", 1, -1)
	platformDisabled := insertGalleryImage(t, consts.DefaultTenantId, "平台停用图片", 2, -1)

	mine, err := NewGalleryService().List(ctx, &model.GalleryListInput{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	if mine.Total != 1 || mine.Items[0].Id != own || !mine.Items[0].Editable || mine.Items[0].Source != model.GallerySourceTenant {
		t.Fatalf("tenant list must contain only its own editable image, got %+v", mine.Items)
	}
	if !strings.Contains(mine.Items[0].Url, "/"+tenant+"/") {
		t.Fatalf("own images must be signed for the tenant, got %s", mine.Items[0].Url)
	}

	platform, err := NewGalleryService().List(ctx, &model.GalleryListInput{Source: model.GallerySourcePlatform, Page: 1, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	ids := galleryIDs(platform.Items)
	if !containsID(ids, platformEnabled) || containsID(ids, platformDisabled) || containsID(ids, own) {
		t.Fatalf("platform list must show enabled built-in images only, got %v", ids)
	}
	for _, item := range platform.Items {
		if item.Editable || item.CreatedBy != 0 || !strings.Contains(item.Url, "/"+consts.DefaultTenantId+"/") {
			t.Fatalf("built-in images must be read-only, signed by the platform and hide platform operators, got %+v", item)
		}
	}

	if err := NewGalleryService().Update(ctx, &model.GalleryUpdateInput{Id: platformEnabled, Name: "改名", Status: 2}); err == nil {
		t.Fatal("a tenant must not edit a built-in image")
	}
	if err := NewGalleryService().Delete(ctx, []int64{platformEnabled}); err == nil {
		t.Fatal("a tenant must not delete a built-in image")
	}
	if err := NewGalleryService().Update(ctx, &model.GalleryUpdateInput{Id: own, Name: "新名字", Sort: new(3), Status: 2}); err != nil {
		t.Fatal(err)
	}
	if err := NewGalleryService().Delete(ctx, []int64{own}); err != nil {
		t.Fatal(err)
	}
	left, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.sys_gallery_image WHERE id IN ($1,$2)", own, platformEnabled)
	if err != nil {
		t.Fatal(err)
	}
	if left.Int() != 1 {
		t.Fatalf("only the tenant's own image may be deleted, %d rows left", left.Int())
	}
}

func containsID(ids []int64, id int64) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}

// 图库模式先放本租户图片再放平台内置图片；固定图片不可用时改为按顺序播放。
func TestLockScreenBackgroundResolvesGalleryImagesPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	second := insertGalleryImage(t, tenant, "第二张", 1, 2)
	first := insertGalleryImage(t, tenant, "第一张", 1, 1)
	disabled := insertGalleryImage(t, tenant, "停用", 2, 0)
	platform := insertGalleryImage(t, consts.DefaultTenantId, "平台图片", 1, 0)

	setTenantLockScreenConfig(t, tenant, map[string]string{
		systemconfig.LockScreenBackgroundModeKey: systemconfig.LockScreenModeGallery,
		systemconfig.LockScreenPlayModeKey:       systemconfig.LockScreenPlayFixed,
		systemconfig.LockScreenImageIDKey:        fmt.Sprint(disabled),
	})
	background, err := NewLockScreenService().Background(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(background.Images))
	for _, image := range background.Images {
		ids = append(ids, image.Id)
	}
	if background.PlayMode != systemconfig.LockScreenPlaySequential || len(ids) < 3 || ids[0] != first || ids[1] != second || !containsID(ids, platform) || containsID(ids, disabled) {
		t.Fatalf("a disabled fixed image must fall back to playing enabled images in order, got mode=%s ids=%v", background.PlayMode, ids)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value=$1 WHERE tenant_id=$2 AND key=$3", fmt.Sprint(platform), tenant, systemconfig.LockScreenImageIDKey); err != nil {
		t.Fatal(err)
	}
	background, err = NewLockScreenService().Background(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if background.PlayMode != systemconfig.LockScreenPlayFixed || len(background.Images) != 1 || background.Images[0].Id != platform || background.Images[0].Source != model.GallerySourcePlatform {
		t.Fatalf("a built-in image can be the fixed lock screen image, got %+v", background)
	}
}

// 管理员没开启个人设置时不能保存；开启后可以保存、使用和恢复沿用租户设置，固定图片必须可用。
func TestLockScreenUserPreferencesFollowTenantPermissionPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	image := insertGalleryImage(t, tenant, "我的背景", 1, 0)
	mine := model.LockScreenSettings{Mode: systemconfig.LockScreenModeGallery, PlayMode: systemconfig.LockScreenPlayFixed, ImageId: image, IntervalSeconds: 30}

	setTenantLockScreenConfig(t, tenant, map[string]string{systemconfig.LockScreenAllowUserOverrideKey: "false"})
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &mine}); err == nil || !strings.Contains(err.Error(), "没有开启") {
		t.Fatalf("saving must be refused while the administrator controls the lock screen, got %v", err)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='true' WHERE tenant_id=$1 AND key=$2", tenant, systemconfig.LockScreenAllowUserOverrideKey); err != nil {
		t.Fatal(err)
	}
	missing := mine
	missing.ImageId = snowflake.GenID()
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &missing}); err == nil || !strings.Contains(err.Error(), "不存在或已停用") {
		t.Fatalf("a fixed image the user cannot see must be rejected, got %v", err)
	}
	invalid := mine
	invalid.IntervalSeconds = 15
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &invalid}); err == nil {
		t.Fatal("an interval outside the allowed options must be rejected")
	}
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &mine}); err != nil {
		t.Fatal(err)
	}
	background, err := NewLockScreenService().Background(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if background.Source != "user" || len(background.Images) != 1 || background.Images[0].Id != image {
		t.Fatalf("the user's own setting must win once allowed, got %+v", background)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='false' WHERE tenant_id=$1 AND key=$2", tenant, systemconfig.LockScreenAllowUserOverrideKey); err != nil {
		t.Fatal(err)
	}
	if background, err = NewLockScreenService().Background(ctx); err != nil {
		t.Fatal(err)
	}
	if background.Source != "tenant" {
		t.Fatalf("turning the permission off must make everyone follow the tenant again, got %s", background.Source)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='true' WHERE tenant_id=$1 AND key=$2", tenant, systemconfig.LockScreenAllowUserOverrideKey); err != nil {
		t.Fatal(err)
	}
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{}); err != nil {
		t.Fatal(err)
	}
	preferences, err := NewLockScreenService().Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !preferences.AllowUserOverride || preferences.User != nil {
		t.Fatalf("resetting must go back to the tenant setting, got %+v", preferences)
	}
}

// 管理员设了自动锁屏时间时，个人只能选更短的时间且不能关闭；管理员后来缩短时间时，超出的个人设置失效；
// 管理员不允许个人设置背景时，仍能保存自动锁屏时间，且不会清掉之前保存的背景。
func TestLockScreenAutoLockStaysWithinTenantLimitPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	actor := bizfixture.InsertGalleryActor(t, tenant)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: actor})
	minutes := func(value int) *int { return &value }
	setTenantLockScreenConfig(t, tenant, map[string]string{
		systemconfig.LockScreenAllowUserOverrideKey: "true",
		systemconfig.LockScreenAutoLockMinutesKey:   "15",
	})
	color := model.LockScreenSettings{Mode: systemconfig.LockScreenModeColor, Color: "#1d4ed8", PlayMode: systemconfig.LockScreenPlaySequential, IntervalSeconds: 30}
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &color, AutoLockMinutes: minutes(10)}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []int{30, 0, 7} {
		if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{AutoLockMinutes: minutes(value)}); err == nil {
			t.Fatalf("%d minutes must be rejected while the tenant locks after 15 minutes", value)
		}
	}
	preferences, err := NewLockScreenService().Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if preferences.AutoLock.Minutes != 10 || preferences.AutoLock.TenantMinutes != 15 || preferences.AutoLock.UserMinutes == nil || preferences.User == nil {
		t.Fatalf("the user's shorter time and background must be kept, got %+v", preferences)
	}

	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='false' WHERE tenant_id=$1 AND key=$2", tenant, systemconfig.LockScreenAllowUserOverrideKey); err != nil {
		t.Fatal(err)
	}
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{Background: &color, AutoLockMinutes: minutes(5)}); err == nil || !strings.Contains(err.Error(), "没有开启") {
		t.Fatalf("a background must be refused while the administrator controls it, got %v", err)
	}
	if err := NewLockScreenService().UpdatePreferences(ctx, model.LockScreenPreferencesInput{AutoLockMinutes: minutes(10)}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value=CASE key WHEN $2 THEN 'true' ELSE '5' END WHERE tenant_id=$1 AND key IN ($2, $3)",
		tenant, systemconfig.LockScreenAllowUserOverrideKey, systemconfig.LockScreenAutoLockMinutesKey); err != nil {
		t.Fatal(err)
	}
	if preferences, err = NewLockScreenService().Preferences(ctx); err != nil {
		t.Fatal(err)
	}
	if preferences.User == nil || preferences.User.Color != color.Color {
		t.Fatalf("saving only the auto-lock time must keep the saved background, got %+v", preferences.User)
	}
	if preferences.AutoLock.Minutes != 5 || preferences.AutoLock.UserMinutes != nil {
		t.Fatalf("10 minutes exceeds the tightened 5-minute limit and must fall back to it, got %+v", preferences.AutoLock)
	}

	// 3 不是可选的时间：租户取值不合法时沿用平台或默认值（不自动锁屏），个人的 10 分钟重新生效。
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_config SET value='3' WHERE tenant_id=$1 AND key=$2", tenant, systemconfig.LockScreenAutoLockMinutesKey); err != nil {
		t.Fatal(err)
	}
	if preferences, err = NewLockScreenService().Preferences(ctx); err != nil {
		t.Fatal(err)
	}
	if preferences.AutoLock.TenantMinutes != 0 || preferences.AutoLock.Minutes != 10 {
		t.Fatalf("an invalid tenant value must fall back to the default, got %+v", preferences.AutoLock)
	}
}

// 按图片名称搜索不区分大小写。
func TestGalleryNameSearchIgnoresCasePostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	stubGallerySigning(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: bizfixture.InsertGalleryActor(t, tenant)})
	want := insertGalleryImage(t, tenant, "Office 大厅", 1, 0)
	insertGalleryImage(t, tenant, "会议室", 1, 0)

	found, err := NewGalleryService().List(ctx, &model.GalleryListInput{Name: "office", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if ids := galleryIDs(found.Items); found.Total != 1 || len(ids) != 1 || ids[0] != want {
		t.Fatalf("search results = %v (total %d), want only %d", ids, found.Total, want)
	}
}
