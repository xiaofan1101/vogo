package runtime

import (
	"testing"

	"vogo/internal/model"
)

func TestPublicConfigNormalizesInvalidSiteValues(t *testing.T) {
	invalid := &model.TenantPublicConfigOutput{}
	applySiteAppearance(invalid, "dark", "red")
	if invalid.Template != "clean" || invalid.BrandColor != "" {
		t.Fatalf("invalid values not normalized: template=%q brandColor=%q", invalid.Template, invalid.BrandColor)
	}
	valid := &model.TenantPublicConfigOutput{}
	applySiteAppearance(valid, "midnight", "#10b981")
	if valid.Template != "midnight" || valid.BrandColor != "#10b981" {
		t.Fatalf("valid values changed: template=%q brandColor=%q", valid.Template, valid.BrandColor)
	}
}
