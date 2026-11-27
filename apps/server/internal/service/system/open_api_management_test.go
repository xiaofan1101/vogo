package system

import (
	"context"
	"strings"
	"testing"
	"time"

	"vogo/utility"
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

// 签名用 openApi.credentialSecret 计算：换一个签名密钥签出的凭据（格式完全合法）同样被拒绝。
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
	secret, err := utility.OpenAPICredentialSecret(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestManagedAPIAccessDefaultsToDeny(t *testing.T) {
	now := time.Now()
	base := managedAPIGate{Registered: true, GroupActive: true, EndpointActive: true, Mode: "token", TokenActive: true, RoleAllowed: true}
	if !base.allows(now) {
		t.Fatal("explicitly authorized request denied")
	}
	for _, mutate := range []func(*managedAPIGate){
		func(g *managedAPIGate) { g.Registered = false },
		func(g *managedAPIGate) { g.GroupActive = false },
		func(g *managedAPIGate) { g.EndpointActive = false },
		func(g *managedAPIGate) { g.Mode = "unknown" },
		func(g *managedAPIGate) { g.TokenActive = false },
		func(g *managedAPIGate) { g.RoleAllowed = false },
		func(g *managedAPIGate) { expired := now.Add(-time.Second); g.ExpiresAt = &expired },
	} {
		candidate := base
		mutate(&candidate)
		if candidate.allows(now) {
			t.Fatal("incomplete authorization accepted")
		}
	}
	base.Mode = "public"
	base.TokenActive = false
	base.RoleAllowed = false
	if !base.allows(now) {
		t.Fatal("explicit public registration should not require a token")
	}
	base.GroupActive = false
	if base.allows(now) {
		t.Fatal("public mode bypassed a disabled group")
	}
}
