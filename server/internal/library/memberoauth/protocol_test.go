package memberoauth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"github.com/golang-jwt/jwt/v5"
	"math/big"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestAppleRevocationAcceptsEmptyResponseAndNotificationsDoNotRequireExpiration(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(ec)
	cfg := Config{Provider: "apple", ClientID: "service", PrimaryAppID: "primary", TeamID: "team", KeyID: "sign", PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))}
	client := NewClient()
	client.http.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://appleid.apple.com/auth/revoke" {
			t.Fatal("unexpected revoke endpoint")
		}
		_ = r.ParseForm()
		if r.Form.Get("token") != "fixture-refresh" || r.Form.Get("client_secret") == "" {
			t.Fatal("missing revoke proof")
		}
		return jsonResponse(""), nil
	})
	if err := client.RevokeApple(context.Background(), cfg, "fixture-refresh"); err != nil {
		t.Fatal(err)
	}
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks, _ := json.Marshal(map[string]any{"keys": []map[string]string{{"kid": "key", "kty": "RSA", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	client.http.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://appleid.apple.com/auth/keys" {
			t.Fatal("wrong keys")
		}
		return jsonResponse(string(jwks)), nil
	})
	claims := jwt.MapClaims{"iss": "https://appleid.apple.com", "aud": "primary", "iat": time.Now().Unix(), "jti": "event", "events": map[string]any{"type": "consent-revoked", "sub": "subject", "event_time": time.Now().Unix()}}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "key"
	raw, _ := token.SignedString(key)
	if _, err := client.AppleEvent(context.Background(), cfg, raw); err != nil {
		t.Fatal("valid event with no exp rejected")
	}
	cfg.PrimaryAppID = "wrong"
	if _, err := client.AppleEvent(context.Background(), cfg, raw); err == nil {
		t.Fatal("wrong notification audience accepted")
	}
}
func TestAlipayVerifiesExactSignedResponseAndRejectsTampering(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	cfg := Config{Provider: "alipay", ClientID: "app", SubjectType: "open_id", CallbackURL: "https://login.test/cb", PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))}
	sign := func(raw string) string {
		h := sha256.Sum256([]byte(raw))
		s, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		return base64.StdEncoding.EncodeToString(s)
	}
	for _, tamper := range []bool{false, true} {
		client := NewClient()
		client.http.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
			_ = r.ParseForm()
			if !VerifyAlipaySignature(cfg.PublicKey, alipayCanonical(r.Form, false), r.Form.Get("sign")) {
				t.Fatal("invalid outgoing signature")
			}
			raw := `{ "open_id": "verified", "access_token": "token" }`
			sig := sign(raw)
			if tamper {
				raw = `{"open_id":"attacker","access_token":"token"}`
			}
			body := `{"alipay_system_oauth_token_response":` + raw + `,"sign":"` + sig + `"}`
			return jsonResponse(body), nil
		})
		id, err := client.Exchange(context.Background(), cfg, "code", "", "")
		if tamper && err == nil {
			t.Fatal("tampered identity accepted")
		}
		if !tamper && (err != nil || id.Subject != "verified") {
			t.Fatal("valid raw response rejected")
		}
	}
	values := url.Values{"app_id": {"app"}, "sign_type": {"RSA2"}, "notify_id": {"event"}, "biz_content": {`{"open_id":"verified"}`}}
	values.Set("sign", sign(alipayCanonical(values, true)))
	if !VerifyAlipayEvent(cfg, values) {
		t.Fatal("valid notification rejected")
	}
	values.Add("app_id", "other")
	if VerifyAlipayEvent(cfg, values) {
		t.Fatal("duplicate notification values accepted")
	}
}
