package bizctx

import (
	"context"
	"testing"
)

func TestTenantNormalizationAndTrustedContext(t *testing.T) {
	for input, want := range map[string]string{"": "default", " \t": "default", " tenant_a ": "tenant_a"} {
		if got := NormalizeTenantID(input); got != want {
			t.Fatalf("normalize %q=%q want %q", input, got, want)
		}
	}
	ctx := context.Background()
	if got := TenantIDOrDefault(ctx); got != "default" {
		t.Fatalf("missing tenant=%q", got)
	}
	ctx = WithValues(ctx, Values{TenantID: "tenant_b", UserID: 9})
	if TenantIDOrDefault(ctx) != "tenant_b" || UserID(ctx) != 9 {
		t.Fatal("trusted tenant/user context lost")
	}
}
