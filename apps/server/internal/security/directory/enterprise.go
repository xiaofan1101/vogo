package directory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"vogo/internal/security/outboundhttp"
)

// HR sources own imported records and departments, never login credentials or grants.
func (c Config) DataOnly() bool { return c.Kind == "moka" || c.Kind == "beisen" }
func (c Config) OIDC() bool {
	switch c.Kind {
	case "okta", "authing", "entra", "google_workspace", "keycloak", "oidc":
		return true
	}
	return false
}

func (c Config) issuer() string {
	switch c.Kind {
	case "entra":
		return "https://login.microsoftonline.com/" + strings.ToLower(c.CorpID) + "/v2.0"
	case "google_workspace":
		return "https://accounts.google.com"
	default:
		return c.IssuerURL
	}
}

func secureURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" ||
		strings.Contains(u.Path, "..") || strings.ContainsAny(raw, "\r\n\\") {
		return nil, errors.New("身份源地址必须是无查询参数的 HTTPS 地址")
	}
	return u, nil
}

func (c Config) validateEnterprise() error {
	if c.AppID == "" || c.Secret == "" {
		return errors.New("请填写应用标识和密钥")
	}
	if len(c.Secret) > 32768 || len(c.DirectorySecret) > 32768 {
		return errors.New("身份源密钥过长")
	}
	if c.CAPEM != "" {
		return errors.New("HTTPS 身份源的自签名 CA 请安装到服务器系统信任库")
	}
	if c.OIDC() {
		u, err := secureURL(c.issuer())
		if err != nil || strings.HasSuffix(c.issuer(), "/") {
			return errors.New("请填写准确的 OIDC Issuer，不带末尾斜杠")
		}
		callback, err := url.Parse(c.RedirectURL)
		if err != nil || callback.Hostname() == "" || callback.User != nil || callback.RawQuery != "" ||
			callback.Fragment != "" || !strings.HasSuffix(callback.Path, "/auth/identity-callback") ||
			(callback.Scheme != "https" && !(callback.Scheme == "http" && (callback.Hostname() == "localhost" || callback.Hostname() == "127.0.0.1"))) {
			return errors.New("回调地址必须是本站的 /auth/identity-callback 页面")
		}
		if c.Kind == "okta" && u.Path != "" {
			return errors.New("Okta 请使用组织授权服务器 Issuer（仅域名），不使用 /oauth2/default")
		}
		if c.Kind == "keycloak" && !regexp.MustCompile("/realms/[^/]+$").MatchString(u.Path) {
			return errors.New("Keycloak Issuer 必须包含 /realms/实际 Realm 名称")
		}
	}
	switch c.Kind {
	case "okta":
		if c.DirectorySecret == "" {
			return errors.New("请填写 Okta 只读目录 API Token")
		}
	case "authing":
		if c.CorpID == "" || c.DirectorySecret == "" {
			return errors.New("请填写 Authing 用户池 ID 和管理密钥")
		}
	case "entra":
		if !regexp.MustCompile("(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$").MatchString(c.CorpID) {
			return errors.New("Entra ID 必须配置单一目录的 Tenant ID（UUID）")
		}
	case "google_workspace":
		if c.CorpID == "" || c.CorpID == "my_customer" || c.DirectoryUser == "" {
			return errors.New("请填写 Google Workspace 实际 Customer ID 和委派管理员邮箱")
		}
		if _, err := googleServiceAccount(c.DirectorySecret); err != nil {
			return err
		}
	case "keycloak":
		if c.DirectoryAppID == "" || c.DirectorySecret == "" {
			return errors.New("请填写 Keycloak 目录服务账号 Client ID 和 Secret")
		}
	case "moka":
		if c.CorpID == "" || c.AgentID == "" {
			return errors.New("请填写 Moka entCode 和组织接口编码")
		}
		key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(c.DirectorySecret))
		if err != nil || key.N.BitLen() < 2048 {
			return errors.New("Moka 签名需要至少 2048 位 RSA 私钥")
		}
	case "beisen":
		if len(c.RootIDs) != 1 || !regexp.MustCompile("^[1-9][0-9]*$").MatchString(c.RootIDs[0]) {
			return errors.New("北森需要配置一个根组织 OId")
		}
	}
	return nil
}

type enterpriseProvider struct {
	cfg      Config
	client   *http.Client
	token    string
	metadata *oidcMetadata
}

func newEnterprise(c Config) (*enterpriseProvider, error) {
	// Tenant settings cannot authorize private network access.
	policy, err := outboundhttp.NewPolicy(strings.Split(os.Getenv("VOGO_IDENTITY_HTTP_ALLOWED_ORIGINS"), ","), nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	client := outboundhttp.NewClient(policy, 20*time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &enterpriseProvider{cfg: c, client: client}, nil
}

func (p *enterpriseProvider) request(ctx context.Context, method, target string, headers http.Header, input any, out any) (http.Header, error) {
	var body io.Reader
	contentType := "application/json"
	if form, ok := input.(url.Values); ok {
		body = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return nil, ErrUnavailable
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header = headers.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", contentType)
	res, err := p.client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, ErrIncomplete
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(out) != nil {
		return nil, ErrIncomplete
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, ErrIncomplete
	}
	return res.Header, nil
}

func bearer(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }
func (p *enterpriseProvider) Authenticate(context.Context, string, string) (User, error) {
	return User{}, ErrCredentials
}
func (p *enterpriseProvider) Exchange(context.Context, string) (User, error) {
	// OIDC requires ExchangeAuthorization, with browser-bound PKCE and nonce.
	return User{}, ErrCredentials
}
func (p *enterpriseProvider) Snapshot(ctx context.Context) (Snapshot, error) {
	var snap Snapshot
	var err error
	switch p.cfg.Kind {
	case "okta":
		snap, err = p.oktaSnapshot(ctx)
	case "authing":
		snap, err = p.authingSnapshot(ctx)
	case "entra":
		snap, err = p.entraSnapshot(ctx)
	case "google_workspace":
		snap, err = p.googleSnapshot(ctx)
	case "keycloak":
		snap, err = p.keycloakSnapshot(ctx)
	case "moka":
		snap, err = p.mokaSnapshot(ctx)
	case "beisen":
		snap, err = p.beisenSnapshot(ctx)
	default:
		err = ErrUnavailable
	}
	if err != nil {
		return Snapshot{}, err
	}
	if err = snap.Validate(); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}
func (p *enterpriseProvider) User(ctx context.Context, id string) (User, error) {
	if p.cfg.DataOnly() || id == "" || len(id) > 512 {
		return User{}, ErrCredentials
	}
	switch p.cfg.Kind {
	case "okta":
		return p.oktaUser(ctx, id)
	case "authing":
		return p.authingUser(ctx, id)
	case "entra":
		return p.entraUser(ctx, id)
	case "google_workspace":
		return p.googleUser(ctx, id)
	case "keycloak":
		return p.keycloakUser(ctx, id)
	}
	return User{}, ErrCredentials
}

// Keep next-page credentials on the same API collection. Response URLs are untrusted.
func sameCollection(first, next string) bool {
	a, ea := url.Parse(first)
	b, eb := url.Parse(next)
	return ea == nil && eb == nil && a.Scheme == "https" && b.Scheme == a.Scheme &&
		b.Host == a.Host && b.Path == a.Path && b.RawPath == "" && b.User == nil && b.Fragment == ""
}
