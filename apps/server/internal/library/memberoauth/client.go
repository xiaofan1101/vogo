package memberoauth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// No caller-supplied discovery, token or userinfo endpoint is accepted.
type Client struct{ http *http.Client }

func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) request(ctx context.Context, method, endpoint string, form url.Values, bearer string, out any) error {
	var body io.Reader
	if method == http.MethodGet && len(form) > 0 {
		endpoint += "?" + form.Encode()
	} else if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return ErrAuthorization
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Vogo-Member-Login")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return ErrAuthorization
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ErrAuthorization
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return ErrAuthorization
	}
	if out == nil {
		if len(bytes.TrimSpace(data)) != 0 {
			return ErrAuthorization
		}
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(out) != nil {
		return ErrAuthorization
	}
	if d.Decode(new(any)) != io.EOF {
		return ErrAuthorization
	}
	return nil
}

func (c *Client) Exchange(ctx context.Context, cfg Config, code, verifier, nonce string) (Identity, error) {
	if cfg.Validate() != nil || code == "" || len(code) > 8192 {
		return Identity{}, ErrAuthorization
	}
	var identity Identity
	var err error
	switch cfg.Provider {
	case "github":
		identity, err = c.github(ctx, cfg, code, verifier)
	case "google", "apple":
		identity, err = c.oidc(ctx, cfg, code, nonce)
	case "wechat_open", "wechat_mp":
		identity, err = c.wechat(ctx, cfg, code)
	case "qq":
		identity, err = c.qq(ctx, cfg, code)
	case "douyin":
		identity, err = c.douyin(ctx, cfg, code)
	case "alipay":
		identity, err = c.alipay(ctx, cfg, code)
	default:
		err = ErrUnsupported
	}
	if err != nil {
		return Identity{}, err
	}
	if identity.Subject == "" || len(identity.Subject) > 512 || strings.ContainsAny(identity.Subject, "\x00\r\n") {
		return Identity{}, ErrAuthorization
	}
	identity.Nickname = truncate(identity.Nickname, 100)
	identity.Email = truncate(identity.Email, 254)
	return identity, nil
}

func truncate(s string, size int) string {
	r := []rune(s)
	if len(r) > size {
		return string(r[:size])
	}
	return s
}

func (c *Client) github(ctx context.Context, cfg Config, code, verifier string) (Identity, error) {
	if !ValidChallenge(verifier) {
		return Identity{}, ErrAuthorization
	}
	var token struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	err := c.request(ctx, "POST", "https://github.com/login/oauth/access_token", url.Values{"client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}, "code": {code}, "redirect_uri": {cfg.CallbackURL}, "code_verifier": {verifier}}, "", &token)
	if err != nil || token.Error != "" || token.AccessToken == "" {
		return Identity{}, ErrAuthorization
	}
	var user struct {
		ID    json.Number `json:"id"`
		Name  string      `json:"name"`
		Login string      `json:"login"`
	}
	if c.request(ctx, "GET", "https://api.github.com/user", nil, token.AccessToken, &user) != nil {
		return Identity{}, ErrAuthorization
	}
	id, err := strconv.ParseInt(user.ID.String(), 10, 64)
	if err != nil || id <= 0 {
		return Identity{}, ErrAuthorization
	}
	if user.Name == "" {
		user.Name = user.Login
	}
	return Identity{Subject: strconv.FormatInt(id, 10), Nickname: user.Name}, nil
}

func (c *Client) wechat(ctx context.Context, cfg Config, code string) (Identity, error) {
	var token struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		ErrCode     int    `json:"errcode"`
	}
	err := c.request(ctx, "GET", "https://api.weixin.qq.com/sns/oauth2/access_token", url.Values{"appid": {cfg.ClientID}, "secret": {cfg.ClientSecret}, "code": {code}, "grant_type": {"authorization_code"}}, "", &token)
	if err != nil || token.ErrCode != 0 || token.AccessToken == "" || token.OpenID == "" {
		return Identity{}, ErrAuthorization
	}
	var user struct {
		OpenID   string `json:"openid"`
		UnionID  string `json:"unionid"`
		Nickname string `json:"nickname"`
		ErrCode  int    `json:"errcode"`
	}
	err = c.request(ctx, "GET", "https://api.weixin.qq.com/sns/userinfo", url.Values{"access_token": {token.AccessToken}, "openid": {token.OpenID}, "lang": {"zh_CN"}}, "", &user)
	if err != nil || user.ErrCode != 0 || user.OpenID != token.OpenID {
		return Identity{}, ErrAuthorization
	}
	return Identity{Subject: user.OpenID, UnionID: user.UnionID, Nickname: user.Nickname}, nil
}

func (c *Client) qq(ctx context.Context, cfg Config, code string) (Identity, error) {
	var token struct {
		AccessToken string `json:"access_token"`
		Error       any    `json:"error"`
	}
	err := c.request(ctx, "GET", "https://graph.qq.com/oauth2.0/token", url.Values{"client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}, "code": {code}, "redirect_uri": {cfg.CallbackURL}, "grant_type": {"authorization_code"}, "fmt": {"json"}}, "", &token)
	if err != nil || token.AccessToken == "" || token.Error != nil {
		return Identity{}, ErrAuthorization
	}
	var me struct {
		ClientID string `json:"client_id"`
		OpenID   string `json:"openid"`
		Error    any    `json:"error"`
	}
	err = c.request(ctx, "GET", "https://graph.qq.com/oauth2.0/me", url.Values{"access_token": {token.AccessToken}, "fmt": {"json"}}, "", &me)
	if err != nil || me.Error != nil || me.ClientID != cfg.ClientID || me.OpenID == "" {
		return Identity{}, ErrAuthorization
	}
	var user struct {
		Ret      *int   `json:"ret"`
		Nickname string `json:"nickname"`
	}
	err = c.request(ctx, "GET", "https://graph.qq.com/user/get_user_info", url.Values{"access_token": {token.AccessToken}, "oauth_consumer_key": {cfg.ClientID}, "openid": {me.OpenID}}, "", &user)
	if err != nil || user.Ret == nil || *user.Ret != 0 {
		return Identity{}, ErrAuthorization
	}
	return Identity{Subject: me.OpenID, Nickname: user.Nickname}, nil
}

func (c *Client) douyin(ctx context.Context, cfg Config, code string) (Identity, error) {
	var token struct {
		Data struct {
			AccessToken string `json:"access_token"`
			OpenID      string `json:"open_id"`
			ErrorCode   *int   `json:"error_code"`
		} `json:"data"`
	}
	err := c.request(ctx, "POST", "https://open.douyin.com/oauth/access_token/", url.Values{"client_key": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}, "code": {code}, "grant_type": {"authorization_code"}}, "", &token)
	if err != nil || token.Data.ErrorCode == nil || *token.Data.ErrorCode != 0 || token.Data.AccessToken == "" || token.Data.OpenID == "" {
		return Identity{}, ErrAuthorization
	}
	// The token response identifies the user; profile permission is already part of the requested scope.
	return Identity{Subject: token.Data.OpenID}, nil
}
