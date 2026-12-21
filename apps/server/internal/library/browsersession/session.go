// Package browsersession 管理后台和会员浏览器会话。开放接口等独立协议不调用本包。
package browsersession

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/requestorigin"
	"vogo/internal/library/token"
)

type Scope string

const (
	Admin     Scope = "admin"
	Member    Scope = "member"
	Header          = "X-CSRF-Token"
	Anonymous       = "anonymous"
)

// CookieName 生产和 HTTPS 使用 __Host- 前缀，禁止父域或其它路径覆盖。
// 仅开发环境本机 HTTP 有单独名称，升级到 HTTPS 后不读取开发 Cookie。
func (s Scope) CookieName(r *http.Request, purpose string) string {
	prefix := "__Host-vogo-"
	if requestorigin.LocalHTTP(r) {
		prefix = "vogo-dev-"
	}
	return prefix + string(s) + "-" + purpose
}

func (s Scope) Token(r *http.Request) string {
	cookie, err := r.Cookie(s.CookieName(r, "session"))
	if err != nil {
		return ""
	}
	return cookie.Value
}

// proof 对已签名且包含独立会话 ID 的凭据做单向摘要。JS 只能读到该摘要，不能据此登录。
// 匿名登录也要求同源及显式自定义头，拦截跨站表单提交。
func (s Scope) proof(raw string) string {
	if raw == "" {
		return Anonymous
	}
	sum := sha256.Sum256([]byte("vogo.csrf." + string(s) + "\x00" + raw))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Allows 校验请求的站点及写请求证明，不信任客户端自行提交的 csrf Cookie。
func (s Scope) Allows(r *http.Request) bool {
	if !requestorigin.AllowsBrowserSession(r) {
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return len(r.Header.Values("Origin")) == 0 || requestorigin.IsSameOrigin(r)
	}
	if !requestorigin.IsSameOrigin(r) || len(r.Header.Values(Header)) != 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get(Header)), []byte(s.proof(s.Token(r)))) == 1
}

// Issue 从服务端刚签发的凭据取得实际有效期，避免浏览器在会话失效后继续提示已登录。
func (s Scope) Issue(ctx context.Context, raw string) error {
	var expires time.Time
	if s == Admin {
		claims, err := token.ParseAccessToken(ctx, raw)
		if err != nil {
			return err
		}
		expires = claims.ExpiresAt.Time
	} else {
		claims, err := token.ParseMemberAccessToken(ctx, raw)
		if err != nil {
			return err
		}
		expires = claims.ExpiresAt.Time
	}
	r := ghttp.RequestFromCtx(ctx)
	s.write(r.Response.Writer, r.Request, raw, expires)
	return nil
}

func (s Scope) Clear(r *ghttp.Request) {
	s.write(r.Response.Writer, r.Request, "", time.Unix(1, 0))
}

func (s Scope) write(w http.ResponseWriter, r *http.Request, raw string, expires time.Time) {
	w.Header().Set("Cache-Control", "no-store")
	c := http.Cookie{
		Name: s.CookieName(r, "session"), Value: raw, Path: "/", HttpOnly: true,
		Secure: !requestorigin.LocalHTTP(r), SameSite: http.SameSiteLaxMode, Expires: expires,
	}
	if raw == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, &c)
	c.Name, c.HttpOnly = s.CookieName(r, "csrf"), false
	if raw != "" {
		c.Value = s.proof(raw)
	}
	http.SetCookie(w, &c)
}
