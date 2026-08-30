package bizctx

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestValuesPreferExplicitBusinessContext(t *testing.T) {
	ctx := WithValues(context.Background(), Values{
		TenantID:  "tenant-a",
		UserID:    42,
		Username:  "alice",
		TraceID:   "trace-a",
		ClientIP:  "127.0.0.1",
		UserAgent: "test-agent",
		Host:      "tenant.example.com",
	})

	if got := TenantID(ctx); got != "tenant-a" {
		t.Fatalf("TenantID() = %q", got)
	}
	if got := UserID(ctx); got != 42 {
		t.Fatalf("UserID() = %d", got)
	}
	if got := Username(ctx); got != "alice" {
		t.Fatalf("Username() = %q", got)
	}
	if got := TraceID(ctx); got != "trace-a" {
		t.Fatalf("TraceID() = %q", got)
	}
	if got := ClientIP(ctx); got != "127.0.0.1" {
		t.Fatalf("ClientIP() = %q", got)
	}
	if got := UserAgent(ctx); got != "test-agent" {
		t.Fatalf("UserAgent() = %q", got)
	}
	if got := Host(ctx); got != "tenant.example.com" {
		t.Fatalf("Host() = %q", got)
	}
}

func TestValuesAreEmptyOutsideRequestContext(t *testing.T) {
	ctx := context.Background()
	if got := Current(ctx); got != (Values{}) {
		t.Fatalf("Current() = %#v", got)
	}
}

func TestWithValuesMergesExistingBusinessContext(t *testing.T) {
	ctx := WithValues(context.Background(), Values{TraceID: "trace-a", Host: "tenant.example.com"})
	ctx = WithValues(ctx, Values{TenantID: "tenant-a", UserID: 42, Username: "alice"})
	got := Current(ctx)
	if got.TraceID != "trace-a" || got.Host != "tenant.example.com" || got.TenantID != "tenant-a" || got.UserID != 42 || got.Username != "alice" {
		t.Fatalf("business context merge lost fields: %#v", got)
	}
}

func TestBusinessContextHasNoHTTPTransportDependency(t *testing.T) {
	source, err := os.ReadFile("context.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, forbidden := range []string{"ghttp", "RequestFromCtx", "CtxKeyTenantId"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("business context must not depend on HTTP transport: found %q", forbidden)
		}
	}
}
