package directory

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Federation providers authenticate one person; they cannot enumerate a directory.
type FederationConfig struct {
	AuthorizationURL string       `json:"authorizationUrl"`
	TokenURL         string       `json:"tokenUrl"`
	UserInfoURL      string       `json:"userInfoUrl"`
	JWKSURL          string       `json:"jwksUrl"`
	TokenAuthMethod  string       `json:"tokenAuthMethod"`
	Scopes           []string     `json:"scopes"`
	Fields           ClaimMapping `json:"fields"`
	SAML             SAMLConfig   `json:"saml"`
}

// JSON providers use RFC 6901 JSON pointers. SAML uses exact attribute names.
// The stable identity is always sub for OIDC; SAML defaults to stable NameID.
type ClaimMapping struct {
	Subject     string `json:"subject"`
	Username    string `json:"username"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Groups      string `json:"groups"`
	Active      string `json:"active"`
	ActiveValue string `json:"activeValue"`
}

func (c Config) LoginOnly() bool { return slices.Contains([]string{"oauth2", "oidc", "saml"}, c.Kind) }

func (c Config) validateFederation() error {
	if c.Federation == nil || c.AppID == "" || len(c.AppID) > 512 || len(c.Secret) > 32768 {
		return errors.New("请填写协议配置与应用标识")
	}
	u, err := url.Parse(c.RedirectURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" ||
		!strings.HasSuffix(u.Path, "/auth/identity-callback") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return errors.New("回调地址必须是本站的 /auth/identity-callback 页面")
	}
	f := c.Federation
	if c.Kind == "saml" {
		return c.validateSAML()
	}
	if c.Kind == "oidc" {
		if _, err := secureURL(c.IssuerURL); err != nil {
			return errors.New("请填写准确的 OIDC Issuer")
		}
		if f.Fields.Subject != "" && f.Fields.Subject != "/sub" {
			return errors.New("OIDC 稳定身份固定使用 sub")
		}
	} else if f.AuthorizationURL == "" || f.TokenURL == "" || f.UserInfoURL == "" || f.Fields.Subject == "" {
		return errors.New("OAuth 2.0 需要授权、令牌、用户信息地址及稳定用户 ID 映射")
	}
	for _, endpoint := range []string{f.AuthorizationURL, f.TokenURL, f.UserInfoURL, f.JWKSURL} {
		if endpoint != "" {
			if _, err := secureURL(endpoint); err != nil {
				return errors.New("协议端点必须使用无查询参数的 HTTPS 地址")
			}
		}
	}
	if !slices.Contains([]string{"", "client_secret_basic", "client_secret_post", "none"}, f.TokenAuthMethod) {
		return errors.New("不支持的客户端认证方式")
	}
	if f.TokenAuthMethod != "none" && c.Secret == "" || f.TokenAuthMethod == "none" && c.Secret != "" {
		return errors.New("客户端密钥与认证方式不匹配")
	}
	if len(f.Scopes) > 32 {
		return errors.New("Scope 数量过多")
	}
	for _, scope := range f.Scopes {
		if scope == "" || len(scope) > 256 || strings.IndexFunc(scope, func(r rune) bool { return r < 0x21 || r > 0x7e || r == '"' || r == '\\' }) >= 0 {
			return errors.New("Scope 格式无效")
		}
	}
	for _, path := range []string{f.Fields.Subject, f.Fields.Username, f.Fields.Name, f.Fields.Email, f.Fields.Phone, f.Fields.Groups, f.Fields.Active} {
		if path != "" && (!strings.HasPrefix(path, "/") || len(path) > 512 || !validPointer(path)) {
			return errors.New("字段映射需使用 JSON Pointer，例如 /sub 或 /data/id")
		}
	}
	if f.Fields.Active != "" && f.Fields.ActiveValue == "" {
		return errors.New("请填写启用状态对应值")
	}
	return nil
}

func validPointer(path string) bool {
	for i := 0; i < len(path); i++ {
		if path[i] == '~' {
			i++
			if i == len(path) || path[i] != '0' && path[i] != '1' {
				return false
			}
		}
	}
	return true
}

func claimAt(claims object, pointer string) (any, bool) {
	if pointer == "" {
		return nil, false
	}
	var value any = claims
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		var ok bool
		switch data := value.(type) {
		case object:
			value, ok = data[part]
		case map[string]any:
			value, ok = data[part]
		case []any:
			i, err := strconv.Atoi(part)
			ok = err == nil && i >= 0 && i < len(data) && strconv.Itoa(i) == part
			if ok {
				value = data[i]
			}
		}
		if !ok {
			return nil, false
		}
	}
	return value, true
}

func scalarClaim(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

func mappedUser(c Config, claims object, subject string, lookup func(object, string) (any, bool)) (User, error) {
	m := c.Federation.Fields
	if subject == "" {
		value, ok := lookup(claims, m.Subject)
		if !ok {
			return User{}, ErrCredentials
		}
		subject, ok = scalarClaim(value)
		if !ok {
			return User{}, ErrCredentials
		}
	}
	u := User{ID: subject, Username: subject, Active: true, ProfileFields: map[string]bool{}}
	for _, field := range []struct {
		path    string
		dest    *string
		profile string
	}{
		{m.Username, &u.Username, ""}, {m.Name, &u.Name, "name"}, {m.Email, &u.Email, "email"}, {m.Phone, &u.Phone, "phone"},
	} {
		if field.path == "" {
			continue
		}
		value, ok := lookup(claims, field.path)
		if !ok {
			continue
		}
		*field.dest, ok = scalarClaim(value)
		if !ok {
			return User{}, ErrCredentials
		}
		if field.profile != "" {
			u.ProfileFields[field.profile] = true
		}
	}
	if m.Groups != "" {
		if value, ok := lookup(claims, m.Groups); ok {
			switch v := value.(type) {
			case string:
				u.Groups = []string{v}
			case []any:
				if len(v) > 2000 {
					return User{}, ErrCredentials
				}
				for _, group := range v {
					s, ok := group.(string)
					if !ok {
						return User{}, ErrCredentials
					}
					u.Groups = append(u.Groups, s)
				}
			default:
				return User{}, ErrCredentials
			}
		}
	}
	for _, group := range u.Groups {
		if group == "" || len(group) > 512 {
			return User{}, ErrCredentials
		}
	}
	if m.Active != "" {
		v, exists := lookup(claims, m.Active)
		s, ok := scalarClaim(v)
		u.Active = exists && ok && s == m.ActiveValue
	}
	if u.Validate() != nil || !u.Active {
		return User{}, ErrCredentials
	}
	return u, nil
}

func (p *enterpriseProvider) oauthAuthorization(state, browser string) (string, error) {
	verifier, _ := FlowSecrets(state, browser)
	if verifier == "" {
		return "", ErrCredentials
	}
	f := p.cfg.Federation
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {p.cfg.AppID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"},
		"state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	if len(f.Scopes) > 0 {
		q.Set("scope", strings.Join(f.Scopes, " "))
	}
	return f.AuthorizationURL + "?" + q.Encode(), nil
}

func (p *enterpriseProvider) exchangeOAuth(ctx context.Context, code, state, browser string) (User, error) {
	verifier, _ := FlowSecrets(state, browser)
	if verifier == "" || code == "" {
		return User{}, ErrCredentials
	}
	f := p.cfg.Federation
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.cfg.RedirectURL}, "code_verifier": {verifier}}
	headers := p.clientAuthentication(form, f.TokenAuthMethod)
	var tokens object
	if _, err := p.request(ctx, "POST", f.TokenURL, headers, form, &tokens); err != nil {
		return User{}, err
	}
	return p.federatedUserInfo(ctx, f.UserInfoURL, tokens, "")
}

func (p *enterpriseProvider) clientAuthentication(form url.Values, method string) http.Header {
	headers := http.Header{}
	switch method {
	case "none":
		form.Set("client_id", p.cfg.AppID)
	case "client_secret_post":
		form.Set("client_id", p.cfg.AppID)
		form.Set("client_secret", p.cfg.Secret)
	default:
		headers.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(p.cfg.AppID)+":"+url.QueryEscape(p.cfg.Secret))))
	}
	return headers
}

func (p *enterpriseProvider) federatedUserInfo(ctx context.Context, endpoint string, tokens object, expectedSubject string) (User, error) {
	token, ok := tokens["access_token"].(string)
	if !ok || token == "" || len(token) > 32768 || !strings.EqualFold(str(tokens["token_type"]), "Bearer") {
		return User{}, ErrCredentials
	}
	var claims object
	if _, err := p.request(ctx, "GET", endpoint, bearer(token), nil, &claims); err != nil {
		return User{}, err
	}
	if expectedSubject != "" && claims["sub"] != expectedSubject {
		return User{}, ErrCredentials
	}
	return mappedUser(p.cfg, claims, expectedSubject, claimAt)
}

// Config tests do not pretend to verify an end-user's credentials.
func TestFederationConnection(ctx context.Context, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if cfg.Kind == "oidc" {
		p, err := newEnterprise(cfg)
		if err != nil {
			return err
		}
		_, err = p.discover(ctx)
		return err
	}
	return nil
}
