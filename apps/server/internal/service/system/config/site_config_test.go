package config

import "testing"

func TestValidateRuntimeValueSiteTemplate(t *testing.T) {
	for _, value := range []string{"clean", "gradient", "midnight"} {
		if err := ValidateRuntimeValue(SiteTemplateKey, value); err != nil {
			t.Fatalf("template %q rejected: %v", value, err)
		}
	}
	for _, value := range []string{"", "Clean", "dark"} {
		if err := ValidateRuntimeValue(SiteTemplateKey, value); err == nil {
			t.Fatalf("template %q accepted", value)
		}
	}
}

func TestValidateRuntimeValueBrandColor(t *testing.T) {
	for _, value := range []string{"", "#1d4ed8", "#ABCDEF"} {
		if err := ValidateRuntimeValue(SiteBrandColorKey, value); err != nil {
			t.Fatalf("brand color %q rejected: %v", value, err)
		}
	}
	for _, value := range []string{"1d4ed8", "#fff", "#1d4ed8;", "red"} {
		if err := ValidateRuntimeValue(SiteBrandColorKey, value); err == nil {
			t.Fatalf("brand color %q accepted", value)
		}
	}
}

func TestValidateRuntimeValueTimezone(t *testing.T) {
	if err := ValidateRuntimeValue("system.timezone", "Asia/Shanghai"); err != nil {
		t.Fatalf("valid timezone rejected: %v", err)
	}
	if err := ValidateRuntimeValue("system.timezone", "Mars/Base"); err == nil {
		t.Fatal("invalid timezone accepted")
	}
	if err := ValidateRuntimeValue("upload.maxSizeMb", "anything"); err != nil {
		t.Fatalf("unvalidated key rejected: %v", err)
	}
}

func TestNormalizeSiteValues(t *testing.T) {
	cases := []struct{ got, want string }{
		{NormalizeSiteTemplate("x"), "clean"},
		{NormalizeSiteTemplate(" gradient "), "gradient"},
		{NormalizeSiteBrandColor("red"), ""},
		{NormalizeSiteBrandColor("#10B981"), "#10B981"},
	}
	for _, item := range cases {
		if item.got != item.want {
			t.Fatalf("normalize = %q, want %q", item.got, item.want)
		}
	}
}
