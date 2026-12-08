package directory

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestFederationConfig(t *testing.T) {
	for _, kind := range []string{"oauth2", "oidc"} {
		t.Run(kind, func(t *testing.T) {
			var c Config
			if err := json.Unmarshal([]byte(`{"kind":"`+kind+`","appId":"client","secret":"secret","issuerUrl":"https://id.example","redirectUrl":"https://app.example/admin/auth/identity-callback","federation":{"authorizationUrl":"https://id.example/authorize","tokenUrl":"https://id.example/token","userInfoUrl":"https://id.example/me","tokenAuthMethod":"client_secret_basic","scopes":["profile"],"fields":{"subject":"/id","username":"/login","groups":"/groups"}}}`), &c); err != nil {
				t.Fatal(err)
			}
			if kind == "oidc" {
				c.Federation.Fields.Subject = "/sub"
			}
			if err := c.Validate(); err != nil {
				t.Fatalf("configured generic provider must be supported: %v", err)
			}
		})
	}
}

func federationFixture() Config {
	return Config{Kind: "oauth2", AppID: "client", Secret: "secret", RedirectURL: "https://app.example/admin/auth/identity-callback", IssuerURL: "https://id.example", Federation: &FederationConfig{AuthorizationURL: "https://id.example/authorize", TokenURL: "https://id.example/token", UserInfoURL: "https://id.example/me", Fields: ClaimMapping{Subject: "/data/id", Username: "/data/login", Groups: "/groups", Active: "/active", ActiveValue: "true"}}}
}

func TestFederationConfigRejectsUnsafeAndLegacySettings(t *testing.T) {
	for _, change := range []func(*Config){
		func(c *Config) { c.Kind = "oauth1" }, func(c *Config) { c.Kind = "saml1" },
		func(c *Config) { c.Federation.TokenURL = "http://id.example/token" },
		func(c *Config) { c.Federation.TokenURL = "https://user:pass@id.example/token" },
		func(c *Config) { c.Federation.Fields.Subject = "/bad~x" },
		func(c *Config) { c.Federation.Fields.Subject = "" },
		func(c *Config) { c.Federation.TokenAuthMethod = "none" },
		func(c *Config) { c.RedirectURL = "https://app.example/redirect?target=evil" },
	} {
		c := federationFixture()
		change(&c)
		if c.Validate() == nil {
			t.Fatal("unsafe/legacy configuration accepted")
		}
	}
}

func TestFederationOAuthCodePKCEAndClaims(t *testing.T) {
	state, browser := strings.Repeat("a", 64), strings.Repeat("b", 64)
	verifier, _ := FlowSecrets(state, browser)
	for _, method := range []string{"client_secret_basic", "client_secret_post", "none"} {
		t.Run(method, func(t *testing.T) {
			c := federationFixture()
			c.Federation.TokenAuthMethod = method
			if method == "none" {
				c.Secret = ""
			}
			p, err := newEnterprise(c)
			if err != nil {
				t.Fatal(err)
			}
			infoRead := false
			p.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
				var value any
				switch r.URL.Path {
				case "/token":
					if err := r.ParseForm(); err != nil {
						t.Fatal(err)
					}
					if r.Form.Get("code_verifier") != verifier || r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("redirect_uri") != c.RedirectURL || r.Form.Get("code") != "one-use" {
						t.Fatal("code exchange lost binding")
					}
					id, secret, basic := r.BasicAuth()
					if method == "client_secret_basic" && (!basic || id != c.AppID || secret != c.Secret || r.Form.Has("client_secret")) {
						t.Fatal("incorrect basic auth")
					}
					if method == "client_secret_post" && (basic || r.Form.Get("client_id") != c.AppID || r.Form.Get("client_secret") != c.Secret) {
						t.Fatal("incorrect post auth")
					}
					if method == "none" && (basic || r.Form.Has("client_secret") || r.Form.Get("client_id") != c.AppID) {
						t.Fatal("public client leaked credentials")
					}
					value = object{"access_token": "access", "token_type": "Bearer"}
				case "/me":
					infoRead = true
					if r.Header.Get("Authorization") != "Bearer access" {
						t.Fatal("userinfo missing access token")
					}
					value = object{"data": object{"id": json.Number("9007199254740993"), "login": "alice"}, "groups": []string{"employees"}, "active": true}
				default:
					t.Fatal("unexpected directory request")
				}
				raw, _ := json.Marshal(value)
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
			})
			location, err := p.oauthAuthorization(state, browser)
			if err != nil {
				t.Fatal(err)
			}
			parsed, _ := url.Parse(location)
			sum := sha256.Sum256([]byte(verifier))
			if parsed.Query().Get("state") != state || parsed.Query().Get("code_challenge_method") != "S256" || parsed.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) {
				t.Fatal("authorization missing state/PKCE")
			}
			u, err := p.exchangeOAuth(context.Background(), "one-use", state, browser)
			if err != nil || !infoRead || u.ID != "9007199254740993" || u.Username != "alice" || !u.InGroup("employees") {
				t.Fatalf("incorrect mapped user: %+v %v", u, err)
			}
		})
	}
}

func TestFederationClaimsRejectAmbiguousSubjectsAndGroups(t *testing.T) {
	c := federationFixture()
	for _, raw := range []string{
		`{"data":{"id":{},"login":"a"},"active":true}`,
		`{"data":{"id":"id","login":"a"},"active":false}`,
		`{"data":{"id":"id","login":"a"},"active":true,"groups":[{"name":"admin"}]}`,
		`{"data":{"id":"id","login":"a"},"active":true,"groups":{"admin":true}}`,
	} {
		var m object
		json.Unmarshal([]byte(raw), &m)
		if _, err := mappedUser(c, m, "", claimAt); err == nil {
			t.Fatal("ambiguous claims accepted")
		}
	}
	value, ok := claimAt(object{"a/b": object{"~": []any{"found"}}}, "/a~1b/~0/0")
	if !ok || value != "found" {
		t.Fatal("JSON Pointer escape mismatch")
	}
}

func TestFederationOIDCVerifiedClaimsAndUserInfoSubject(t *testing.T) {
	state, browser := strings.Repeat("a", 64), strings.Repeat("b", 64)
	_, nonce := FlowSecrets(state, browser)
	for _, scenario := range []string{"id-token", "userinfo", "wrong-userinfo-sub", "untrusted-discovery"} {
		t.Run(scenario, func(t *testing.T) {
			c := federationFixture()
			c.Kind = "oidc"
			c.Federation.Fields.Subject = "/sub"
			c.Federation.Fields.Username = "/preferred_username"
			c.Federation.Fields.Active = ""
			c.Federation.UserInfoURL = ""
			c.Federation.AuthorizationURL = ""
			c.Federation.TokenURL = ""
			if strings.Contains(scenario, "userinfo") {
				c.Federation.UserInfoURL = "https://profile.example/me"
			}
			p, err := newEnterprise(c)
			if err != nil {
				t.Fatal(err)
			}
			p.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
				var value any
				switch r.URL.Path {
				case "/.well-known/openid-configuration":
					endpoint := "https://id.example/token"
					if scenario == "untrusted-discovery" {
						endpoint = "https://evil.example/token"
					}
					value = object{"issuer": c.IssuerURL, "authorization_endpoint": "https://id.example/authorize", "token_endpoint": endpoint, "jwks_uri": "https://id.example/keys", "response_types_supported": []string{"code"}}
				case "/keys":
					value = testJWKS(t)
				case "/token":
					value = object{"id_token": signedEnterpriseToken(t, jwt.MapClaims{"iss": c.IssuerURL, "sub": "subject", "preferred_username": "alice", "aud": c.AppID, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "nonce": nonce}), "access_token": "access", "token_type": "Bearer"}
				case "/me":
					sub := "subject"
					if scenario == "wrong-userinfo-sub" {
						sub = "another"
					}
					value = object{"sub": sub, "preferred_username": "alice"}
				default:
					t.Fatal("generic OIDC performed unexpected directory read")
				}
				raw, _ := json.Marshal(value)
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
			})
			user, err := p.exchangeAuthorization(context.Background(), "code", state, browser)
			good := scenario == "id-token" || scenario == "userinfo"
			if good && (err != nil || user.ID != "subject" || user.Username != "alice") || !good && err == nil {
				t.Fatalf("unexpected OIDC result: %v", err)
			}
		})
	}
}

func TestFederationOIDCIssuerTrailingSlashRemainsExact(t *testing.T) {
	c := federationFixture()
	c.Kind = "oidc"
	c.IssuerURL = "https://id.example/tenant/"
	c.Federation.Fields.Subject = "/sub"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	p, err := newEnterprise(c)
	if err != nil {
		t.Fatal(err)
	}
	p.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://id.example/tenant/.well-known/openid-configuration" {
			t.Fatal("incorrect discovery path")
		}
		raw, _ := json.Marshal(object{"issuer": c.IssuerURL, "authorization_endpoint": c.Federation.AuthorizationURL, "token_endpoint": c.Federation.TokenURL, "jwks_uri": "https://id.example/keys", "response_types_supported": []string{"code"}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	metadata, err := p.discover(context.Background())
	if err != nil || metadata.Issuer != c.IssuerURL {
		t.Fatalf("issuer was normalized instead of compared exactly: %v", err)
	}
}
