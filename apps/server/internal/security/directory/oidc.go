package directory

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type oidcMetadata struct {
	Issuer                string
	AuthorizationEndpoint string
	TokenEndpoint         string
	JWKSURI               string
	AuthMethods           []string
	UserInfoEndpoint      string
}

// FlowSecrets derives independent, high-entropy values from the HttpOnly browser
// secret and one-use state. The database stores only their hashes; no new plaintext
// verifier storage is needed. Knowing the public state cannot recover the verifier.
func FlowSecrets(state, browser string) (verifier, nonce string) {
	if len(state) != 64 || len(browser) != 64 {
		return "", ""
	}
	if _, err := hex.DecodeString(state); err != nil {
		return "", ""
	}
	if _, err := hex.DecodeString(browser); err != nil {
		return "", ""
	}
	v := sha256.Sum256([]byte("vogo.enterprise.pkce\x00" + browser + "\x00" + state))
	n := sha256.Sum256([]byte("vogo.enterprise.nonce\x00" + browser + "\x00" + state))
	return base64.RawURLEncoding.EncodeToString(v[:]), base64.RawURLEncoding.EncodeToString(n[:])
}

func Authorization(ctx context.Context, cfg Config, state, browser string) (string, error) {
	if cfg.Kind == "saml" {
		return cfg.samlAuthorization(state, browser)
	}
	if cfg.Kind == "oauth2" {
		p, err := newEnterprise(cfg)
		if err != nil {
			return "", err
		}
		return p.oauthAuthorization(state, browser)
	}
	if !cfg.OIDC() {
		return cfg.AuthorizationURL(state)
	}
	p, err := newEnterprise(cfg)
	if err != nil {
		return "", err
	}
	return p.authorization(ctx, state, browser)
}
func ExchangeAuthorization(ctx context.Context, provider Provider, cfg Config, code, state, browser string) (User, error) {
	if cfg.Kind == "oauth2" {
		p, ok := provider.(*enterpriseProvider)
		if !ok {
			return User{}, ErrCredentials
		}
		return p.exchangeOAuth(ctx, code, state, browser)
	}
	if !cfg.OIDC() {
		return provider.Exchange(ctx, code)
	}
	p, ok := provider.(*enterpriseProvider)
	if !ok {
		return User{}, ErrCredentials
	}
	return p.exchangeAuthorization(ctx, code, state, browser)
}

func (p *enterpriseProvider) discover(ctx context.Context) (*oidcMetadata, error) {
	if p.metadata != nil {
		return p.metadata, nil
	}
	issuer := p.cfg.issuer()
	var raw object
	// Discovery removes a terminating slash only from the request path. Issuer
	// and ID Token comparisons retain the exact configured string (OIDC Discovery 4.1).
	if _, err := p.request(ctx, "GET", strings.TrimSuffix(issuer, "/")+"/.well-known/openid-configuration", nil, nil, &raw); err != nil {
		return nil, err
	}
	m := &oidcMetadata{Issuer: str(raw["issuer"]), AuthorizationEndpoint: str(raw["authorization_endpoint"]),
		TokenEndpoint: str(raw["token_endpoint"]), JWKSURI: str(raw["jwks_uri"]), AuthMethods: stringsOf(raw["token_endpoint_auth_methods_supported"])}
	m.UserInfoEndpoint = str(raw["userinfo_endpoint"])
	if m.Issuer != issuer || !slices.Contains(stringsOf(raw["response_types_supported"]), "code") {
		return nil, ErrUnavailable
	}
	origin, err := secureURL(issuer)
	if err != nil {
		return nil, ErrUnavailable
	}
	pinned := map[string]bool{}
	if p.cfg.Kind == "oidc" {
		f := p.cfg.Federation
		for _, pair := range []struct {
			value  string
			target *string
		}{{f.AuthorizationURL, &m.AuthorizationEndpoint}, {f.TokenURL, &m.TokenEndpoint}, {f.JWKSURL, &m.JWKSURI}, {f.UserInfoURL, &m.UserInfoEndpoint}} {
			if pair.value != "" {
				*pair.target = pair.value
				pinned[pair.value] = true
			}
		}
	}
	for _, endpoint := range []string{m.AuthorizationEndpoint, m.TokenEndpoint, m.JWKSURI} {
		u, err := secureURL(endpoint)
		if err != nil {
			return nil, ErrUnavailable
		}
		if u.Host != origin.Host && !pinned[endpoint] {
			// Google's discovery uses three published origins.
			if p.cfg.Kind != "google_workspace" ||
				!slices.Contains([]string{"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://www.googleapis.com/oauth2/v3/certs"}, endpoint) {
				return nil, ErrUnavailable
			}
		}
	}
	p.metadata = m
	return m, nil
}

func (p *enterpriseProvider) authorization(ctx context.Context, state, browser string) (string, error) {
	verifier, nonce := FlowSecrets(state, browser)
	if verifier == "" {
		return "", ErrCredentials
	}
	m, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {p.cfg.AppID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"},
		"scope": {"openid profile email"}, "state": {state}, "nonce": {nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "code_challenge_method": {"S256"}}
	if p.cfg.Kind == "oidc" {
		scopes := append([]string{"openid"}, p.cfg.Federation.Scopes...)
		q.Set("scope", strings.Join(scopes, " "))
	}
	return m.AuthorizationEndpoint + "?" + q.Encode(), nil
}

func (p *enterpriseProvider) exchangeAuthorization(ctx context.Context, code, state, browser string) (User, error) {
	verifier, nonce := FlowSecrets(state, browser)
	if verifier == "" || code == "" {
		return User{}, ErrCredentials
	}
	m, err := p.discover(ctx)
	if err != nil {
		return User{}, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.cfg.RedirectURL}, "code_verifier": {verifier}}
	headers := http.Header{}
	if p.cfg.Kind == "oidc" {
		method := p.cfg.Federation.TokenAuthMethod
		if method == "" {
			method = "client_secret_basic"
		}
		if len(m.AuthMethods) > 0 && !slices.Contains(m.AuthMethods, method) {
			return User{}, ErrCredentials
		}
		headers = p.clientAuthentication(form, method)
	} else if slices.Contains(m.AuthMethods, "client_secret_post") {
		form.Set("client_id", p.cfg.AppID)
		form.Set("client_secret", p.cfg.Secret)
	} else if len(m.AuthMethods) == 0 || slices.Contains(m.AuthMethods, "client_secret_basic") {
		headers.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(p.cfg.AppID)+":"+url.QueryEscape(p.cfg.Secret))))
	} else {
		return User{}, ErrUnavailable
	}
	var tokens object
	if _, err = p.request(ctx, "POST", m.TokenEndpoint, headers, form, &tokens); err != nil {
		return User{}, err
	}
	raw := str(tokens["id_token"])
	claims, err := p.verifyIDToken(ctx, m, raw, nonce)
	if err != nil {
		return User{}, err
	}
	id, _ := claims.GetSubject()
	if p.cfg.Kind == "oidc" {
		if p.cfg.Federation.UserInfoURL != "" {
			return p.federatedUserInfo(ctx, p.cfg.Federation.UserInfoURL, tokens, id)
		}
		return mappedUser(p.cfg, object(claims), id, claimAt)
	}
	if p.cfg.Kind == "entra" {
		tenant, _ := claims["tid"].(string)
		if !strings.EqualFold(tenant, p.cfg.CorpID) {
			return User{}, ErrCredentials
		}
		id, _ = claims["oid"].(string) // sub is pairwise; Graph uses the tenant's object ID.
	}
	u, err := p.User(ctx, id) // Re-read enabled status and memberships; ID tokens are not directory snapshots.
	if err != nil || u.ID != id || !u.Active {
		return User{}, ErrCredentials
	}
	return u, nil
}

func (p *enterpriseProvider) verifyIDToken(ctx context.Context, m *oidcMetadata, raw, nonce string) (jwt.MapClaims, error) {
	if raw == "" || len(raw) > 32768 || nonce == "" {
		return nil, ErrCredentials
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" || len(kid) > 256 {
			return nil, ErrCredentials
		}
		var keys object
		if _, err := p.request(ctx, "GET", m.JWKSURI, nil, nil, &keys); err != nil {
			return nil, err
		}
		if !listPayload(keys, "keys") || len(array(keys["keys"])) > 100 {
			return nil, ErrCredentials
		}
		var selected *rsa.PublicKey
		for _, item := range array(keys["keys"]) {
			key := obj(item)
			if str(key["kid"]) != kid || str(key["kty"]) != "RSA" {
				continue
			}
			if alg := str(key["alg"]); alg != "" && alg != "RS256" {
				continue
			}
			if use := str(key["use"]); use != "" && use != "sig" {
				continue
			}
			if ops, ok := key["key_ops"]; ok && !slices.Contains(stringsOf(ops), "verify") {
				continue
			}
			n, ne := base64.RawURLEncoding.DecodeString(str(key["n"]))
			e, ee := base64.RawURLEncoding.DecodeString(str(key["e"]))
			if ne != nil || ee != nil || len(n) < 256 || len(n) > 1024 || len(e) == 0 || len(e) > 4 || selected != nil {
				return nil, ErrCredentials
			}
			exponent := new(big.Int).SetBytes(e).Int64()
			if exponent < 3 || exponent > 2147483647 || exponent%2 == 0 {
				return nil, ErrCredentials
			}
			selected = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent)}
		}
		if selected == nil {
			return nil, ErrCredentials
		}
		return selected, nil
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(p.cfg.AppID), jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(), jwt.WithJSONNumber(), jwt.WithLeeway(30*time.Second))
	if err != nil {
		return nil, ErrCredentials
	}
	issuer, _ := claims.GetIssuer()
	if issuer != m.Issuer && !(p.cfg.Kind == "google_workspace" && issuer == "accounts.google.com") {
		return nil, ErrCredentials
	}
	if issued, err := claims.GetIssuedAt(); err != nil || issued == nil {
		return nil, ErrCredentials
	}
	subject, err := claims.GetSubject()
	if err != nil || subject == "" || len(subject) > 512 {
		return nil, ErrCredentials
	}
	aud, err := claims.GetAudience()
	if err != nil || (len(aud) > 1 && claims["azp"] != p.cfg.AppID) {
		return nil, ErrCredentials
	}
	if azp, ok := claims["azp"]; ok && azp != p.cfg.AppID {
		return nil, ErrCredentials
	}
	value, _ := claims["nonce"].(string)
	if subtle.ConstantTimeCompare([]byte(value), []byte(nonce)) != 1 {
		return nil, ErrCredentials
	}
	return claims, nil
}
