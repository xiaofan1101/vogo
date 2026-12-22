package config

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

// 内置模板的版本是模板的发布时间常量：改了模板正文却没改版本，会员同意的版本就分不清新旧内容。
// 正文的摘要固定在这里，改模板时测试失败，提醒同时更新 DefaultLegalVersion 和这里的摘要。
func TestDefaultLegalTemplatesArePinnedToTheirVersion(t *testing.T) {
	const pinnedVersion = "2026-12-04T00:00:00Z"
	pinned := map[string]string{
		"user-agreement":      "080facc539aa41d1939f7a492063da0e815fff20148524ec8fc44f3f2d2f3ee3",
		"privacy-policy":      "a724306865b6ef75e3097a3fe71af378507b1c869dd8f98c7dbe3c566de4693c",
		"developer-agreement": "9c40503ac0e9bba0a2442aca24bd6283b0fc6eef0b9c573dd9ae6c5c0a2f8555",
	}
	for name, content := range map[string]string{"user-agreement": defaultUserAgreement, "privacy-policy": defaultPrivacyPolicy,
		"developer-agreement": defaultDeveloperAgreement} {
		sum := sha256.Sum256([]byte(content))
		if got := hex.EncodeToString(sum[:]); got != pinned[name] || DefaultLegalVersion != pinnedVersion {
			t.Fatalf("%s template changed (sha256 %s): update DefaultLegalVersion to the new release time and the pinned digest", name, got)
		}
	}
	if _, err := time.Parse(time.RFC3339, DefaultLegalVersion); err != nil || len(DefaultLegalVersion) > 32 {
		t.Fatalf("DefaultLegalVersion %q must be an RFC3339 time that fits the 32-character version columns", DefaultLegalVersion)
	}
}

// 模板只能用两个约定的占位符，客服邮箱单独成行，邮箱为空时整行去掉而不留下空的联系方式。
func TestDefaultLegalTemplatesUseOnlyKnownPlaceholders(t *testing.T) {
	placeholder := regexp.MustCompile(`\{\{[^}]*\}\}`)
	for name, content := range map[string]string{"user-agreement": defaultUserAgreement, "privacy-policy": defaultPrivacyPolicy,
		"developer-agreement": defaultDeveloperAgreement} {
		for _, found := range placeholder.FindAllString(content, -1) {
			if found != LegalSystemNamePlaceholder && found != LegalServiceEmailPlaceholder {
				t.Fatalf("%s uses unknown placeholder %s", name, found)
			}
		}
		if !strings.Contains(content, LegalSystemNamePlaceholder) || !strings.Contains(content, "客服邮箱："+LegalServiceEmailPlaceholder+"\n") {
			t.Fatalf("%s must name the operator and list the service email on its own line", name)
		}
		rendered := RenderLegalContent(content, "Nova 教育", "")
		if strings.Contains(rendered, "{{") || strings.Contains(rendered, "客服邮箱") || !strings.Contains(rendered, "Nova 教育") {
			t.Fatalf("%s rendered without a service email still shows placeholders or an empty contact line", name)
		}
	}
}

func TestRenderLegalContentReplacesPlaceholders(t *testing.T) {
	content := "# 标题\n{{systemName}} 是运营者。\n\n客服邮箱：{{serviceEmail}}\n其他内容"
	if got := RenderLegalContent(content, "Nova", "help@nova.example.com"); got != "# 标题\nNova 是运营者。\n\n客服邮箱：help@nova.example.com\n其他内容" {
		t.Fatalf("placeholders not replaced: %q", got)
	}
	if got := RenderLegalContent(content, "Nova", " "); got != "# 标题\nNova 是运营者。\n\n其他内容" {
		t.Fatalf("an empty service email must drop the line with its placeholder: %q", got)
	}
}

func TestEffectiveLegalDocumentPrefersTenantThenPlatformThenTemplate(t *testing.T) {
	tenantAt := gtime.NewFromTime(time.Date(2026, 12, 3, 16, 4, 5, 999, time.FixedZone("CST", 8*3600)))
	platformAt := gtime.NewFromTime(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	tenant := map[string]legalRow{LegalUserAgreementKey: {Key: LegalUserAgreementKey, Value: " 租户协议 \n", UpdatedAt: tenantAt}}
	platform := map[string]legalRow{
		LegalUserAgreementKey: {Key: LegalUserAgreementKey, Value: "平台协议", UpdatedAt: platformAt},
		LegalPrivacyPolicyKey: {Key: LegalPrivacyPolicyKey, Value: "平台政策", UpdatedAt: platformAt},
	}

	if doc := effectiveLegalDocument(LegalUserAgreementKey, tenant, platform); doc.Content != "租户协议" || doc.Version != "2026-12-03T08:04:05Z" || doc.Name != "用户协议" {
		t.Fatalf("the tenant's own agreement must win with its UTC second-precision update time, got %+v", doc)
	}
	if doc := effectiveLegalDocument(LegalPrivacyPolicyKey, tenant, platform); doc.Content != "平台政策" || doc.Version != "2026-11-01T00:00:00Z" {
		t.Fatalf("an unset tenant policy must inherit the platform policy and its version, got %+v", doc)
	}
	if doc := effectiveLegalDocument(LegalPrivacyPolicyKey, nil, nil); doc.Version != DefaultLegalVersion || doc.Content != strings.TrimSpace(defaultPrivacyPolicy) {
		t.Fatalf("without any saved policy the built-in template and its release version apply, got version %q", doc.Version)
	}
	// 绕过写入校验存进来的空值或超长值视为没有设置。
	invalid := map[string]legalRow{LegalUserAgreementKey: {Key: LegalUserAgreementKey, Value: strings.Repeat("长", maxConfigMarkdownLength+1), UpdatedAt: tenantAt}}
	if doc := effectiveLegalDocument(LegalUserAgreementKey, invalid, platform); doc.Content != "平台协议" {
		t.Fatalf("an invalid stored agreement must fall back to the platform agreement, got version %q", doc.Version)
	}
	missingTime := map[string]legalRow{LegalUserAgreementKey: {Key: LegalUserAgreementKey, Value: "协议"}}
	if doc := effectiveLegalDocument(LegalUserAgreementKey, missingTime, nil); doc.Version != legalEpochVersion {
		t.Fatalf("a row without an update time must still have a fixed version, got %q", doc.Version)
	}
}
