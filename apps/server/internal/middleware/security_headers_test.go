package middleware

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

// 入口页的内联脚本按正文原样计算 sha256（与浏览器的 CSP 哈希一致）；外部脚本、空脚本跳过，重复的只出现一次。
func TestInlineScriptHashesMatchBrowserCSPHashes(t *testing.T) {
	page := []byte(`<!doctype html><html><head>
<script src="/admin/_app-config.js"></script>
<script type="module" crossorigin src="/admin/jse/index.js"></script>
</head><body>
<script data-app-loading="inject-js">document.documentElement.classList.add("dark")</script>
<SCRIPT>console.log(1)</SCRIPT>
<script>console.log(1)</script>
<script></script>
<div id="app"></div></body></html>`)
	got := inlineScriptHashes(page)
	want := []string{
		"'sha256-+jXBBVrxtk8tcWi34/+64B/q/AmYPxbCP60MxuNQyBo='",
		"'sha256-CihokcEcBW4atb/CW/XWsvWwbTjqwQlE9nj9ii5ww5M='",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("inlineScriptHashes() = %v, want %v", got, want)
	}
}

func TestPagePolicyAppendsInlineScriptHashesToScriptSrc(t *testing.T) {
	page := []byte(`<script>console.log(1)</script>`)
	hash := "'sha256-CihokcEcBW4atb/CW/XWsvWwbTjqwQlE9nj9ii5ww5M='"
	got := contentSecurityPolicyForPage(DefaultContentSecurityPolicy, page)
	if !strings.Contains(got, "; script-src 'self' "+hash+"; style-src") {
		t.Fatalf("the inline script hash must be appended to script-src, got %s", got)
	}
	if strings.Count(got, hash) != 1 || strings.Replace(got, " "+hash, "", 1) != DefaultContentSecurityPolicy {
		t.Fatalf("only script-src may change, got %s", got)
	}
	if got := contentSecurityPolicyForPage(DefaultContentSecurityPolicy, []byte(`<script src="/a.js"></script>`)); got != DefaultContentSecurityPolicy {
		t.Fatalf("a page without inline scripts keeps the policy, got %s", got)
	}
	// 自定义策略没有 script-src 时不改写：内联脚本按 default-src 处理，由运维自行决定。
	custom := "default-src 'self'; img-src *"
	if got := contentSecurityPolicyForPage(custom, page); got != custom {
		t.Fatalf("a policy without script-src must stay unchanged, got %s", got)
	}
}

func TestConfiguredContentSecurityPolicy(t *testing.T) {
	previous := pageContentSecurityPolicy.Load()
	t.Cleanup(func() { pageContentSecurityPolicy.Store(previous) })
	for _, tc := range []struct {
		name, config, want string
		wantErr            bool
	}{
		{"empty uses the default", `""`, DefaultContentSecurityPolicy, false},
		{"custom value is trimmed", `"  default-src 'self'; script-src 'self' https://cdn.example.com  "`, "default-src 'self'; script-src 'self' https://cdn.example.com", false},
		{"newline is rejected", `"default-src 'self'\nX-Injected: 1"`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter, err := gcfg.NewAdapterContent("server:\n  securityHeaders:\n    contentSecurityPolicy: " + tc.config + "\n")
			if err != nil {
				t.Fatal(err)
			}
			original := g.Cfg().GetAdapter()
			g.Cfg().SetAdapter(adapter)
			t.Cleanup(func() { g.Cfg().SetAdapter(original) })
			err = ConfigureSecurityHeaders(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatal("a policy with control characters must fail startup")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := currentContentSecurityPolicy(); got != tc.want {
				t.Fatalf("policy = %q, want %q", got, tc.want)
			}
		})
	}
}
