package browsersession

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/requestorigin"
)

func TestCookiesAreHostScopedAndSeparatedByAudience(t *testing.T) {
	expires := time.Now().Add(time.Hour).Truncate(time.Second)
	previous := gmode.Mode()
	t.Cleanup(func() { gmode.Set(previous) })
	for _, tc := range []struct {
		mode, site, prefix string
		secure             bool
	}{
		{gmode.PRODUCT, "https://admin.example.com", "__Host-vogo-", true},
		{gmode.PRODUCT, "http://localhost:8888", "__Host-vogo-", true},
		{gmode.DEVELOP, "http://localhost:5666", "vogo-dev-", false},
		{gmode.DEVELOP, "http://127.0.0.1:5666", "vogo-dev-", false},
		{gmode.DEVELOP, "https://localhost:8888", "__Host-vogo-", true},
		{gmode.DEVELOP, "http://localhost.example.com", "__Host-vogo-", true},
	} {
		gmode.Set(tc.mode)
		r := httptest.NewRequest(http.MethodPost, tc.site, nil)
		w := httptest.NewRecorder()
		Admin.write(w, r, "admin-credential", expires)
		Member.write(w, r, "member-credential", expires)
		res := w.Result()
		if len(res.Cookies()) != 4 || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: cookies or cache policy missing", tc.site)
		}
		set := map[string]*http.Cookie{}
		for _, c := range res.Cookies() {
			if c.Secure != tc.secure || c.Domain != "" || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || !c.Expires.Equal(expires) {
				t.Fatalf("%s: invalid cookie attributes for %s", tc.site, c.Name)
			}
			set[c.Name] = c
			r.AddCookie(c)
		}
		for _, s := range []Scope{Admin, Member} {
			name := tc.prefix + string(s)
			session, csrf := set[name+"-session"], set[name+"-csrf"]
			if session == nil || csrf == nil || !session.HttpOnly || csrf.HttpOnly || csrf.Value == session.Value || csrf.Value == "" {
				t.Fatalf("%s: session and proof must be separate", name)
			}
			if s.Token(r) != string(s)+"-credential" {
				t.Fatalf("%s: wrong audience", name)
			}
		}
	}
}

func TestWritesRequireSameOriginAndSessionBoundProof(t *testing.T) {
	ctx := context.Background()
	const site = "https://console.example.com"
	const other = "https://portal.example.com"
	previous := requestorigin.ConfiguredOrigins()
	requestorigin.SetConfiguredOrigins(ctx, []string{other})
	t.Cleanup(func() { requestorigin.SetConfiguredOrigins(ctx, previous) })
	for _, tc := range []struct {
		name, method, origin, session, header string
		accept                                bool
	}{
		{"same-origin anonymous login", "POST", site, "", Anonymous, true},
		{"cross-site login", "POST", other, "", Anonymous, false},
		{"form login", "POST", site, "", "", false},
		{"missing origin", "DELETE", "", "active", Admin.proof("active"), false},
		{"opaque origin", "POST", "null", "active", Admin.proof("active"), false},
		{"port differs", "POST", site + ":444", "active", Admin.proof("active"), false},
		{"allowed CORS site", "PATCH", other, "active", Admin.proof("active"), false},
		{"read from allowed CORS site", "GET", other, "active", "", false},
		{"stream", "GET", "", "active", "", true},
		{"correct proof", "PUT", site, "active", Admin.proof("active"), true},
		{"stale page", "POST", site, "active", Admin.proof("previous"), false},
		{"member proof", "POST", site, "active", Member.proof("active"), false},
		{"anonymous proof on session", "POST", site, "active", Anonymous, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, site+"/action", nil)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.session != "" {
				r.AddCookie(&http.Cookie{Name: Admin.CookieName(r, "session"), Value: tc.session})
			}
			if tc.header != "" {
				r.Header.Set(Header, tc.header)
				// 客户端随意设置一个同值 Cookie 仍不能代替会话证明。
				r.AddCookie(&http.Cookie{Name: Admin.CookieName(r, "csrf"), Value: tc.header})
			}
			if Admin.Allows(r) != tc.accept {
				t.Fatalf("accepted = %v", !tc.accept)
			}
		})
	}
	r := httptest.NewRequest(http.MethodPost, site, nil)
	r.Header.Set("Authorization", "Bearer invalid")
	if Admin.Token(r) != "" || Member.Token(r) != "" {
		t.Fatal("Authorization must not create a browser session")
	}
	r.Header.Set("Origin", site)
	r.Header.Add("Origin", other)
	r.Header.Set(Header, Anonymous)
	if Admin.Allows(r) {
		t.Fatal("ambiguous Origin was accepted")
	}
	r.Header.Set("Origin", site)
	r.Header.Add(Header, Anonymous)
	if Admin.Allows(r) {
		t.Fatal("ambiguous proof was accepted")
	}
}

func TestSessionTransportMustBeSecureOutsideLocalDevelopment(t *testing.T) {
	previous := gmode.Mode()
	t.Cleanup(func() { gmode.Set(previous) })
	for _, tc := range []struct {
		mode, site    string
		proxied, want bool
	}{
		{gmode.DEVELOP, "http://localhost:5666", false, true},
		{gmode.DEVELOP, "http://console.example.com", false, false},
		{gmode.PRODUCT, "http://localhost:5666", false, false},
		{gmode.PRODUCT, "http://console.example.com", false, false},
		{gmode.PRODUCT, "https://console.example.com", false, true},
		{gmode.PRODUCT, "https://console.example.com", true, true},
	} {
		gmode.Set(tc.mode)
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, tc.site, nil)
			if tc.proxied {
				r.TLS = nil
				r = r.WithContext(requestorigin.WithRequestScheme(r.Context(), "https"))
			}
			r.Header.Set("Origin", tc.site)
			r.Header.Set(Header, Anonymous)
			if Admin.Allows(r) != tc.want {
				t.Errorf("%s %s %s proxied=%v: accepted=%v", tc.mode, method, tc.site, tc.proxied, !tc.want)
			}
		}
	}
}
