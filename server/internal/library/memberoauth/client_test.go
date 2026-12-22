package memberoauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func jsonResponse(raw string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Header: make(http.Header)}
}

func TestGithubUsesStableNumericIDAndNeverAcceptsDisplayNameAsIdentity(t *testing.T) {
	for _, id := range []string{"12345", "0", "null", "\"fake\""} {
		t.Run(id, func(t *testing.T) {
			calls := 0
			client := NewClient()
			client.http.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					if r.URL.String() != "https://github.com/login/oauth/access_token" {
						t.Fatal("unexpected token endpoint")
					}
					_ = r.ParseForm()
					if r.Form.Get("code_verifier") == "" {
						t.Fatal("PKCE missing")
					}
					return jsonResponse(`{"access_token":"test-token"}`), nil
				}
				if r.URL.String() != "https://api.github.com/user" || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Fatal("identity request not authenticated")
				}
				return jsonResponse(`{"id":` + id + `,"login":"mutable-name"}`), nil
			})
			verifier, _ := Random()
			identity, err := client.Exchange(context.Background(), Config{Provider: "github", ClientID: "app", CallbackURL: "https://login.example.com/cb"}, "code", verifier, "")
			if id == "12345" {
				if err != nil || identity.Subject != "12345" {
					t.Fatalf("stable ID lost: %v", err)
				}
			} else if err == nil {
				t.Fatal("invalid ID accepted")
			}
		})
	}
}

func TestOIDCRejectsWrongAudienceNonceIssuerAlgorithmAndExpiredToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks, _ := json.Marshal(map[string]any{"keys": []map[string]string{{"kid": "key1", "kty": "RSA", "alg": "RS256", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	for _, change := range []string{"valid", "legacy_google_issuer", "aud", "iss", "nonce", "expired", "algorithm", "azp", "no_exp"} {
		t.Run(change, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": "https://accounts.google.com", "aud": "app", "sub": "stable-subject", "nonce": "expected", "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix()}
			switch change {
			case "legacy_google_issuer":
				claims["iss"] = "accounts.google.com"
			case "aud":
				claims["aud"] = "other"
			case "iss":
				claims["iss"] = "https://evil.test"
			case "nonce":
				claims["nonce"] = "other"
			case "expired":
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			case "azp":
				claims["azp"] = "other"
			case "no_exp":
				delete(claims, "exp")
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = "key1"
			var raw string
			if change == "algorithm" {
				token = jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
				token.Header["kid"] = "key1"
				raw, err = token.SignedString([]byte("test-secret"))
			} else {
				raw, err = token.SignedString(key)
			}
			if err != nil {
				t.Fatal(err)
			}
			client := NewClient()
			client.http.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "oauth2.googleapis.com" {
					body, _ := json.Marshal(map[string]string{"id_token": raw})
					return jsonResponse(string(body)), nil
				}
				if r.URL.String() != "https://www.googleapis.com/oauth2/v3/certs" {
					t.Fatal("untrusted key endpoint")
				}
				return jsonResponse(string(jwks)), nil
			})
			identity, err := client.Exchange(context.Background(), Config{Provider: "google", ClientID: "app", ClientSecret: "secret", CallbackURL: "https://login.example.com/cb"}, "code", "", "expected")
			if change == "valid" || change == "legacy_google_issuer" {
				if err != nil || identity.Subject != "stable-subject" {
					t.Fatalf("valid token rejected: %v", err)
				}
			} else if err == nil {
				t.Fatal("invalid identity accepted")
			}
		})
	}
}

func TestProviderFailuresDoNotReturnUpstreamSecrets(t *testing.T) {
	client := NewClient()
	client.http.Transport = testTransport(func(*http.Request) (*http.Response, error) {
		return jsonResponse(`{"error":"invalid_client","error_description":"secret-and-phone-in-upstream-error"}`), nil
	})
	verifier, _ := Random()
	_, err := client.Exchange(context.Background(), Config{Provider: "github", ClientID: "app", CallbackURL: "https://login.example.com/cb"}, "code", verifier, "")
	if err != ErrAuthorization {
		t.Fatalf("unsafe protocol error: %v", err)
	}
}
