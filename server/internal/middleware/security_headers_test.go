package middleware

import (
	"context"
	"strings"
	"testing"

	systemconfig "vogo/internal/service/system/config"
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

// 入口页 CSP 按后台配置设置，改了不用重启就生效：留空用默认值，自定义值去掉首尾空白；库里的值含换行
// （例如从旧备份恢复）时沿用当前策略，不让它拆出额外的响应头。
func TestConfiguredContentSecurityPolicy(t *testing.T) {
	ctx := context.Background()
	ConfigureSecurityHeaders(ctx)
	use := func(policy string) {
		t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, map[string]string{systemconfig.ContentSecurityPolicyKey: policy}))
	}
	use("")
	if got := currentContentSecurityPolicy(); got != DefaultContentSecurityPolicy {
		t.Fatalf("an empty policy must use the default, got %q", got)
	}
	use("  default-src 'self'; script-src 'self' https://cdn.example.com  ")
	custom := "default-src 'self'; script-src 'self' https://cdn.example.com"
	if got := currentContentSecurityPolicy(); got != custom {
		t.Fatalf("policy = %q, want %q", got, custom)
	}
	use("default-src 'self'\nX-Injected: 1")
	if got := currentContentSecurityPolicy(); got != custom {
		t.Fatalf("a policy with control characters must keep the current policy, got %q", got)
	}
}
