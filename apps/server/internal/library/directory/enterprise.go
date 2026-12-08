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

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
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
		return inputerror.Invalid("directory.app_credentials_required")
	}
	if len(c.Secret) > 32768 || len(c.DirectorySecret) > 32768 {
		return inputerror.Invalid("directory.secret_too_long")
	}
	if c.CAPEM != "" {
		return inputerror.Invalid("directory.custom_ca_unsupported")
	}
	if c.OIDC() {
		u, err := secureURL(c.issuer())
		if err != nil || strings.HasSuffix(c.issuer(), "/") {
			return inputerror.Invalid("directory.oidc_issuer_trailing_slash")
		}
		callback, err := url.Parse(c.RedirectURL)
		if err != nil || callback.Hostname() == "" || callback.User != nil || callback.RawQuery != "" ||
			callback.Fragment != "" || !strings.HasSuffix(callback.Path, "/auth/identity-callback") ||
			(callback.Scheme != "https" && !(callback.Scheme == "http" && (callback.Hostname() == "localhost" || callback.Hostname() == "127.0.0.1"))) {
			return inputerror.Invalid("directory.callback_url_invalid")
		}
		if c.Kind == "okta" && u.Path != "" {
			return inputerror.Invalid("directory.okta_issuer_invalid")
		}
		if c.Kind == "keycloak" && !regexp.MustCompile("/realms/[^/]+$").MatchString(u.Path) {
			return inputerror.Invalid("directory.keycloak_issuer_invalid")
		}
	}
	switch c.Kind {
	case "okta":
		if c.DirectorySecret == "" {
			return inputerror.Invalid("directory.okta_token_required")
		}
	case "authing":
		if c.CorpID == "" || c.DirectorySecret == "" {
			return inputerror.Invalid("directory.authing_credentials_required")
		}
	case "entra":
		if !regexp.MustCompile("(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$").MatchString(c.CorpID) {
			return inputerror.Invalid("directory.entra_tenant_invalid")
		}
	case "google_workspace":
		if c.CorpID == "" || c.CorpID == "my_customer" || c.DirectoryUser == "" {
			return inputerror.Invalid("directory.google_customer_required")
		}
		if _, err := googleServiceAccount(c.DirectorySecret); err != nil {
			return err
		}
	case "keycloak":
		if c.DirectoryAppID == "" || c.DirectorySecret == "" {
			return inputerror.Invalid("directory.keycloak_client_required")
		}
	case "moka":
		if c.CorpID == "" || c.AgentID == "" {
			return inputerror.Invalid("directory.moka_codes_required")
		}
		key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(c.DirectorySecret))
		if err != nil || key.N.BitLen() < 2048 {
			return inputerror.Invalid("directory.moka_key_invalid")
		}
	case "beisen":
		if len(c.RootIDs) != 1 || !regexp.MustCompile("^[1-9][0-9]*$").MatchString(c.RootIDs[0]) {
			return inputerror.Invalid("directory.beisen_root_required")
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
