// Package memberoauth implements member identity protocols without database or administrator account access.
package memberoauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

var ErrAuthorization = errors.New("authorization_failed")
var ErrUnsupported = errors.New("scenario_unsupported")

type Config struct {
	PrimaryAppID string `json:"primaryAppId,omitempty"`
	Provider     string `json:"provider"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	CallbackURL  string `json:"callbackUrl"`
	TeamID       string `json:"teamId,omitempty"`
	KeyID        string `json:"keyId,omitempty"`
	PrivateKey   string `json:"privateKey,omitempty"`
	PublicKey    string `json:"publicKey,omitempty"`
	SubjectType  string `json:"subjectType,omitempty"`
}

type Identity struct {
	Subject     string `json:"subject"`
	SubjectType string `json:"subjectType,omitempty"`
	UnionID     string `json:"unionId,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	Email       string `json:"email,omitempty"`
	// Upstream credentials are short lived protocol output, never frontend response fields.
	RevokeToken string `json:"revokeToken,omitempty"`
}

func Providers() []string {
	return []string{"wechat_open", "wechat_mp", "qq", "douyin", "alipay", "github", "google", "apple"}
}

func Supports(provider, scene string) bool {
	switch scene {
	case "web":
		return provider == "wechat_open" || provider == "qq" || provider == "douyin" || provider == "alipay" || provider == "github" || provider == "google" || provider == "apple"
	case "provider_qr":
		return provider == "wechat_open" || provider == "qq" || provider == "douyin"
	case "in_app":
		return provider == "wechat_mp" || provider == "douyin" || provider == "alipay"
	case "broker_qr", "jsapi":
		return provider == "alipay"
	}
	return false
}

func (c Config) Validate() error {
	known := false
	for _, p := range Providers() {
		if c.Provider == p {
			known = true
		}
	}
	u, err := url.Parse(c.CallbackURL)
	if !known || strings.TrimSpace(c.ClientID) == "" || len(c.ClientID) > 256 || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Opaque != "" {
		return ErrAuthorization
	}
	return nil
}

// ValidateCredentials checks key syntax locally; it does not assert provider approval or make a network request.
func (c Config) ValidateCredentials() error {
	if c.Validate() != nil {
		return ErrAuthorization
	}
	switch c.Provider {
	case "apple":
		_, err := appleSecret(c)
		return err
	case "alipay":
		if c.SubjectType != "open_id" && c.SubjectType != "user_id" {
			return ErrAuthorization
		}
		if _, err := rsaPrivate(c.PrivateKey); err != nil {
			return err
		}
		_, err := rsaPublic(c.PublicKey)
		return err
	default:
		if strings.TrimSpace(c.ClientSecret) == "" {
			return ErrAuthorization
		}
	}
	return nil
}

func (c Config) AuthorizationURL(state, nonce, challenge, scene string) (string, error) {
	if !Supports(c.Provider, scene) {
		return "", ErrUnsupported
	}
	if err := c.Validate(); err != nil {
		return "", err
	}
	if state == "" || len(state) > 100 {
		return "", ErrAuthorization
	}
	q := url.Values{"state": {state}, "redirect_uri": {c.CallbackURL}, "response_type": {"code"}}
	endpoint := ""
	switch c.Provider {
	case "wechat_open", "wechat_mp":
		q.Set("appid", c.ClientID)
		if c.Provider == "wechat_open" {
			endpoint = "https://open.weixin.qq.com/connect/qrconnect"
			q.Set("scope", "snsapi_login")
		} else {
			endpoint = "https://open.weixin.qq.com/connect/oauth2/authorize"
			q.Set("scope", "snsapi_userinfo")
		}
	case "qq":
		endpoint = "https://graph.qq.com/oauth2.0/authorize"
		q.Set("client_id", c.ClientID)
		q.Set("scope", "get_user_info")
	case "douyin":
		endpoint = "https://open.douyin.com/platform/oauth/connect/"
		q.Set("client_key", c.ClientID)
		q.Set("scope", "user_info")
	case "alipay":
		endpoint = "https://openauth.alipay.com/oauth2/publicAppAuthorize.htm"
		q.Set("app_id", c.ClientID)
		q.Set("scope", "auth_base")
		q.Del("response_type")
	case "github":
		if challenge == "" {
			return "", ErrAuthorization
		}
		endpoint = "https://github.com/login/oauth/authorize"
		q.Set("client_id", c.ClientID)
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	case "google":
		endpoint = "https://accounts.google.com/o/oauth2/v2/auth"
		q.Set("client_id", c.ClientID)
		q.Set("scope", "openid profile email")
		q.Set("nonce", nonce)
	case "apple":
		endpoint = "https://appleid.apple.com/auth/authorize"
		q.Set("client_id", c.ClientID)
		q.Set("scope", "name email")
		q.Set("nonce", nonce)
		q.Set("response_mode", "form_post")
	}
	if (c.Provider == "google" || c.Provider == "apple") && nonce == "" {
		return "", ErrAuthorization
	}
	result := endpoint + "?" + q.Encode()
	if strings.HasPrefix(c.Provider, "wechat_") {
		result += "#wechat_redirect"
	}
	return result, nil
}

func Random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func Hash(value string) string {
	h := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(h[:])
}
func ValidChallenge(value string) bool {
	b, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(b) == 32 && len(value) == 43
}
func Equal(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func MAC(key []byte, fields ...string) string {
	m := hmac.New(sha256.New, key)
	for _, field := range fields {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(field)))
		_, _ = m.Write(size[:])
		_, _ = m.Write([]byte(field))
	}
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func OTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
