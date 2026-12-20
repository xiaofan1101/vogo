package user

import (
	"context"
	"strings"
	"testing"

	"vogo/internal/library/bizctx"
)

func TestSavePreferencesRejectsOversizedContentBeforeWriting(t *testing.T) {
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default", UserID: 1})
	oversized := map[string]any{"app": map[string]any{"watermarkContent": strings.Repeat("x", UserPreferencesMaxBytes)}}

	err := Default().UpdatePreferences(ctx, oversized)

	if err == nil || !strings.Contains(err.Error(), "内容过多") {
		t.Fatalf("preferences over %d bytes must be refused, got %v", UserPreferencesMaxBytes, err)
	}
}
