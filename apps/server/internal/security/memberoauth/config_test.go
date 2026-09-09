package memberoauth

import (
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizationBindsStateAndUsesProviderEndpoints(t *testing.T) {
	for _, provider := range Providers() {
		t.Run(provider, func(t *testing.T) {
			cfg := Config{Provider: provider, ClientID: "application", ClientSecret: "secret", CallbackURL: "https://login.example.com/api/v1/member/oauth/callback/" + provider + "/app"}
			scene := "web"
			if provider == "wechat_mp" {
				scene = "in_app"
			}
			raw, err := cfg.AuthorizationURL("unpredictable-state", "request-nonce", "pkce-challenge", scene)
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(raw)
			if err != nil || u.Scheme != "https" || u.Query().Get("state") != "unpredictable-state" {
				t.Fatalf("unbound authorization: %q %v", raw, err)
			}
			if strings.Contains(raw, "secret") {
				t.Fatal("client secret exposed in authorization URL")
			}
			if provider == "github" && (u.Query().Get("code_challenge") != "pkce-challenge" || u.Query().Get("code_challenge_method") != "S256") {
				t.Fatal("PKCE omitted")
			}
			if provider == "apple" && u.Query().Get("response_mode") != "form_post" {
				t.Fatal("Apple must use form_post")
			}
		})
	}
}

func TestUnsupportedQQInAppCannotBeEnabledByCaller(t *testing.T) {
	cfg := Config{Provider: "qq", ClientID: "app", CallbackURL: "https://login.example.com/callback"}
	if _, err := cfg.AuthorizationURL("state", "nonce", "challenge", "in_app"); err == nil {
		t.Fatal("unsupported QQ in-app flow accepted")
	}
	if Supports("github", "broker_qr") || Supports("unknown", "web") {
		t.Fatal("invented provider capability")
	}
}

func TestCallbackRejectsInsecureOrInjectedDestinations(t *testing.T) {
	for _, raw := range []string{"http://login.example.com/cb", "https://user:pass@login.example.com/cb", "https://login.example.com/cb#fragment", "//evil.test/cb", "javascript:alert(1)", "https://login.example.com/cb?tenantId=other"} {
		cfg := Config{Provider: "douyin", ClientID: "app", CallbackURL: raw}
		if _, err := cfg.AuthorizationURL("state", "nonce", "challenge", "web"); err == nil {
			t.Fatalf("accepted callback %q", raw)
		}
	}
}

func TestProofsAndOTPAreBoundToTheirPurpose(t *testing.T) {
	key := []byte("dedicated-test-key-not-for-production")
	mac := MAC(key, "sms", "tenant-a", "+8613800000000", "login", "challenge", "012345")
	for _, fields := range [][]string{{"sms", "tenant-b", "+8613800000000", "login", "challenge", "012345"}, {"sms", "tenant-a", "+8613800000000", "bind_phone", "challenge", "012345"}, {"sms", "tenant-a", "+8613800000000", "login", "other", "012345"}} {
		if Equal(mac, MAC(key, fields...)) {
			t.Fatal("OTP replay across tenant, purpose or challenge")
		}
	}
	if Equal("", "") || Equal(mac, "bad") {
		t.Fatal("empty or invalid proof accepted")
	}
	for i := 0; i < 20; i++ {
		code, err := OTP()
		if err != nil || len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			t.Fatalf("invalid OTP format: %v", err)
		}
		proof, err := Random()
		if err != nil || len(proof) != 43 || !ValidChallenge(Hash(proof)) {
			t.Fatal("invalid browser proof")
		}
	}
}
