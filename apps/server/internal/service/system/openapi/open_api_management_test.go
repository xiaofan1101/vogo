package openapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/token"
	"vogo/internal/model"
)

func TestManagedAPITokenSecretAndRotation(t *testing.T) {
	ctx := context.Background()
	first, key, hash, err := NewManagedAPIToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if key == "" || first == hash || !verifyManagedAPIToken(first, hash) {
		t.Fatal("token must use a one-way digest")
	}
	if public, parsed, err := managedAPICredential(ctx, first, ""); err != nil || public || parsed != key {
		t.Fatal("token key mismatch")
	}
	second, _, _, err := NewManagedAPIToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if verifyManagedAPIToken(second, hash) {
		t.Fatal("rotated/unrelated token accepted")
	}
	for _, value := range []string{"", "*", "Bearer " + first, "legacy-token", first + "x", first[:len(first)-25]} {
		if _, _, err := managedAPICredential(ctx, value, ""); err == nil {
			t.Fatalf("invalid token format accepted: length %d", len(value))
		}
	}
}

// 签名用开放接口凭据签名密钥（系统签名密钥派生的子密钥）计算：换一个签名密钥签出的凭据（格式完全合法）同样被拒绝。
func TestManagedAPICredentialSignedWithAnotherSecretIsRejected(t *testing.T) {
	ctx := context.Background()
	key, secret := strings.Repeat("a", 32), strings.Repeat("b", 64)
	other := []byte("another-open-api-credential-secret-for-tests")
	token := "vogo_api_" + key + "_" + secret + "_" + managedCredentialTag(other, managedTokenSignDomain, key, secret)
	publicKey := "pub_" + key + "_" + managedCredentialTag(other, managedPublicSignDomain, key)
	// publicKey 的签名不能当作 Token 的签名用：两类凭据的签名分属不同用途。
	crossed := "pub_" + key + "_" + managedCredentialTag(utilitySecret(t, ctx), managedTokenSignDomain, key)
	for name, credential := range map[string][2]string{"token": {token, ""}, "public key": {"", publicKey}, "token tag on a public key": {"", crossed}} {
		if _, _, err := managedAPICredential(ctx, credential[0], credential[1]); err == nil {
			t.Errorf("%s signed with another secret or purpose must be rejected", name)
		}
	}
}

func utilitySecret(t *testing.T, ctx context.Context) []byte {
	t.Helper()
	secret, err := token.OpenAPICredentialSecret(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestTokenStateReflectsStatusAndExpiry(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		status  int
		expires *gtime.Time
		want    string
	}{
		{1, nil, "active"},
		{2, nil, "disabled"},
		{1, gtime.NewFromTime(now.Add(-time.Second)), "expired"},
		{1, gtime.NewFromTime(now.Add(24 * time.Hour)), "expiring"},
		{1, gtime.NewFromTime(now.Add(40 * 24 * time.Hour)), "active"},
	} {
		if got := TokenState(tc.status, tc.expires, now); got != tc.want {
			t.Errorf("TokenState(%d, %v) = %s, want %s", tc.status, tc.expires, got, tc.want)
		}
	}
}

func TestAppAllowsIPMatchesAddressesAndNetworks(t *testing.T) {
	if !appAllowsIP(nil, "203.0.113.9") {
		t.Fatal("an empty allowlist must allow every source")
	}
	entries := []string{"203.0.113.0/24", "2001:db8::/32", "198.51.100.7"}
	for ip, want := range map[string]bool{"203.0.113.9": true, "2001:db8::1": true, "198.51.100.7": true, "198.51.100.8": false, "": false, "not-an-ip": false} {
		if got := appAllowsIP(entries, ip); got != want {
			t.Errorf("appAllowsIP(%q) = %t, want %t", ip, got, want)
		}
	}
	if appAllowsIP([]string{"bad entry"}, "203.0.113.9") {
		t.Fatal("an unparsable stored allowlist must deny")
	}
}

func TestNormalizeAppGrantValidatesLimits(t *testing.T) {
	grant, err := normalizeAppGrant(model.OpenAPIAppGrant{ApiCodes: []string{OpenAPIConfigRead, " ", OpenAPIConfigRead}, IpAllowlist: []string{"203.0.113.0/24", "203.0.113.0/24"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(grant.ApiCodes) != 1 || len(grant.IpAllowlist) != 1 || grant.RateLimitPerMinute != AppRateLimitMax || grant.NamespaceScopes == nil {
		t.Fatalf("grant not normalized: %+v", grant)
	}
	for name, bad := range map[string]model.OpenAPIAppGrant{
		"unknown API":           {ApiCodes: []string{"openapi:unknown"}},
		"rate above the limit":  {RateLimitPerMinute: AppRateLimitMax + 1},
		"negative quota":        {DailyQuota: -1},
		"quota above the limit": {DailyQuota: AppDailyQuotaMax + 1},
		"required but empty":    {IpAllowlistRequired: true},
		"bad allowlist entry":   {IpAllowlist: []string{"999.1.1.1"}},
	} {
		if _, err := normalizeAppGrant(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestDenialsKeepTheirReasonBehindAPlainPermissionError(t *testing.T) {
	err := denied(ReasonIPNotAllowed)
	if ReasonOf(err) != ReasonIPNotAllowed || gerror.Code(err).Code() != consts.CodeNoPermission {
		t.Fatalf("denial lost its reason or code: %v", err)
	}
	if code := gerror.Code(limited(ReasonRateLimited)).Code(); code != consts.CodeTooManyRequests {
		t.Fatalf("rate limit must answer 429, got %d", code)
	}
	if ReasonOf(WithScopeMismatch(managedAPIInvalid("openapi.scope_required"))) != ReasonScopeMismatch || ReasonOf(WithScopeMismatch(err)) != ReasonIPNotAllowed {
		t.Fatal("scope mismatch must not override an existing reason")
	}
}
