package config

import (
	"context"
	"testing"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

// legalVersionWithin 要求版本是 [from, to] 之间的 UTC 秒级时间：版本就是保存协议时的修改时间。
func legalVersionWithin(t *testing.T, version string, from, to time.Time) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, version)
	if err != nil || version != at.UTC().Format(time.RFC3339) || at.Before(from.Truncate(time.Second)) || at.After(to) {
		t.Fatalf("version %q must be the UTC save time between %s and %s", version, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
}

// 租户没有设置协议时继承平台的协议和版本；租户自己保存后，版本变成保存时间，平台之后的修改不再影响它；
// 恢复默认后重新使用平台的协议。设置页按 Markdown 类型展示，并标明值的来源。
func TestLegalDocumentsInheritPlatformAndVersionByUpdateTimePostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	platformDocs, err := Config().LegalDocumentsForTenant(platformCtx, consts.DefaultTenantId)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := Config().LegalDocumentsForTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if docs != platformDocs {
		t.Fatalf("a tenant without its own agreement must use the platform documents, got %+v", docs)
	}

	// 平台修改隐私政策：未设置的租户读到平台的正文，版本是平台保存的时间。
	before := time.Now()
	if err = Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{LegalPrivacyPolicyKey: "## 平台隐私政策\n{{systemName}} 处理会员信息。"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := Config().SaveSettings(platformCtx, model.ConfigSaveInput{Reset: []string{LegalPrivacyPolicyKey}}); err != nil {
			t.Errorf("reset platform privacy policy: %v", err)
		}
	})
	if docs, err = Config().LegalDocumentsForTenant(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if docs.PrivacyPolicy.Content != "## 平台隐私政策\n{{systemName}} 处理会员信息。" || docs.UserAgreement != platformDocs.UserAgreement {
		t.Fatalf("the tenant must inherit the platform privacy policy only, got %+v", docs)
	}
	legalVersionWithin(t, docs.PrivacyPolicy.Version, before, time.Now())
	platformPrivacy := docs.PrivacyPolicy

	// 租户自定义用户协议：版本是租户保存的时间，隐私政策仍然继承平台。
	before = time.Now()
	if err = Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{LegalUserAgreementKey: "## 租户用户协议"}}); err != nil {
		t.Fatal(err)
	}
	if docs, err = Config().LegalDocumentsForTenant(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if docs.UserAgreement.Content != "## 租户用户协议" || docs.UserAgreement.Version == platformDocs.UserAgreement.Version || docs.PrivacyPolicy != platformPrivacy {
		t.Fatalf("the tenant's own agreement must replace the inherited one with a new version, got %+v", docs)
	}
	legalVersionWithin(t, docs.UserAgreement.Version, before, time.Now())
	settings, err := Config().Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if setting, ok := settingByKey(t, settings, LegalUserAgreementKey); !ok || setting.Kind != string(KindMarkdown) || setting.Group != LegalGroup || setting.Source != model.ConfigSourceCustom {
		t.Fatalf("the settings page must show the tenant agreement as custom Markdown, got %+v", setting)
	}
	if setting, ok := settingByKey(t, settings, LegalPrivacyPolicyKey); !ok || setting.Source != model.ConfigSourcePlatform {
		t.Fatalf("the settings page must mark the inherited privacy policy as the platform value, got %+v", setting)
	}

	// 恢复默认后重新使用平台的用户协议和版本。
	if err = Config().SaveSettings(ctx, model.ConfigSaveInput{Reset: []string{LegalUserAgreementKey}}); err != nil {
		t.Fatal(err)
	}
	if docs, err = Config().LegalDocumentsForTenant(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	if docs.UserAgreement != platformDocs.UserAgreement {
		t.Fatalf("resetting the tenant agreement must restore the platform agreement, got %+v", docs.UserAgreement)
	}
}
