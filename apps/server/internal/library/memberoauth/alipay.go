package memberoauth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/url"
	"sort"
	"strings"
	"time"
)

func rsaPrivate(raw string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, ErrAuthorization
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if r, ok := key.(*rsa.PrivateKey); ok && r.N.BitLen() >= 2048 {
			return r, nil
		}
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil && key.N.BitLen() >= 2048 {
		return key, nil
	}
	return nil, ErrAuthorization
}
func rsaPublic(raw string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, ErrAuthorization
	}
	var key any
	if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
		key = cert.PublicKey
	} else {
		key, _ = x509.ParsePKIXPublicKey(block.Bytes)
	}
	if r, ok := key.(*rsa.PublicKey); ok && r.N.BitLen() >= 2048 {
		return r, nil
	}
	return nil, ErrAuthorization
}
func alipayCanonical(values url.Values, notification bool) string {
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if len(v) != 1 || v[0] == "" || k == "sign" || (notification && k == "sign_type") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	return strings.Join(parts, "&")
}
func VerifyAlipaySignature(publicKey, content, signature string) bool {
	key, err := rsaPublic(publicKey)
	if err != nil {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	digest := sha256.Sum256([]byte(content))
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) == nil
}
func VerifyAlipayEvent(cfg Config, values url.Values) bool {
	if cfg.Provider != "alipay" || values.Get("app_id") != cfg.ClientID || values.Get("sign_type") != "RSA2" {
		return false
	}
	for _, v := range values {
		if len(v) != 1 {
			return false
		}
	}
	return VerifyAlipaySignature(cfg.PublicKey, alipayCanonical(values, true), values.Get("sign"))
}
func (c *Client) alipay(ctx context.Context, cfg Config, code string) (Identity, error) {
	key, err := rsaPrivate(cfg.PrivateKey)
	if err != nil {
		return Identity{}, err
	}
	values := url.Values{"app_id": {cfg.ClientID}, "method": {"alipay.system.oauth.token"}, "format": {"JSON"}, "charset": {"utf-8"}, "sign_type": {"RSA2"}, "timestamp": {time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05")}, "version": {"1.0"}, "grant_type": {"authorization_code"}, "code": {code}}
	digest := sha256.Sum256([]byte(alipayCanonical(values, false)))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return Identity{}, ErrAuthorization
	}
	values.Set("sign", base64.StdEncoding.EncodeToString(signature))
	var response struct {
		Data json.RawMessage `json:"alipay_system_oauth_token_response"`
		Sign string          `json:"sign"`
	}
	if c.request(ctx, "POST", "https://openapi.alipay.com/gateway.do", values, "", &response) != nil || !VerifyAlipaySignature(cfg.PublicKey, string(response.Data), response.Sign) {
		return Identity{}, ErrAuthorization
	}
	var token struct {
		Code        string `json:"code"`
		OpenID      string `json:"open_id"`
		UserID      string `json:"user_id"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(response.Data, &token) != nil || (token.Code != "" && token.Code != "10000") || token.AccessToken == "" {
		return Identity{}, ErrAuthorization
	}
	if cfg.SubjectType == "user_id" && token.UserID != "" {
		return Identity{Subject: token.UserID, SubjectType: "user_id"}, nil
	}
	if (cfg.SubjectType == "" || cfg.SubjectType == "open_id") && token.OpenID != "" {
		return Identity{Subject: token.OpenID, SubjectType: "open_id"}, nil
	}
	return Identity{}, ErrAuthorization
}
