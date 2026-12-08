package i18n

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
)

func TestParseAcceptLanguage(t *testing.T) {
	cases := map[string]Lang{
		"":                                 ZhCN,
		"zh-CN":                            ZhCN,
		"zh-TW,zh;q=0.9":                   ZhCN,
		"en-US":                            EnUS,
		"en-GB,en;q=0.9,zh-CN;q=0.8":       EnUS,
		"zh-CN;q=0.5,en;q=0.9":             EnUS,
		"ja-JP,ja;q=0.9":                   EnUS,
		"*":                                EnUS,
		"not a language header at all ;;;": ZhCN,
	}
	for header, want := range cases {
		if got := ParseAcceptLanguage(header); got != want {
			t.Errorf("ParseAcceptLanguage(%q) = %s, want %s", header, got, want)
		}
	}
}

func TestLanguageComesFromTheBusinessContext(t *testing.T) {
	if got := FromContext(context.Background()); got != ZhCN {
		t.Fatalf("without a request language = %s, want %s", got, ZhCN)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(EnUS)})
	if got := FromContext(ctx); got != EnUS {
		t.Fatalf("request language = %s, want %s", got, EnUS)
	}
}

func TestRenderSubstitutesParametersAndNestedMessages(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.too_large": "{name}不能超过 {max}", "demo.field": "上传大小"},
		EnUS: {"demo.too_large": "{name} cannot exceed {max}", "demo.field": "Upload size"},
	})
	defer restore()

	params := Params{"name": M("demo.field"), "max": 100}
	if got := Text(ZhCN, "demo.too_large", params); got != "上传大小不能超过 100" {
		t.Fatalf("zh = %q", got)
	}
	if got := Text(EnUS, "demo.too_large", params); got != "Upload size cannot exceed 100" {
		t.Fatalf("en = %q", got)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(EnUS)})
	if got := T(ctx, "demo.field", nil); got != "Upload size" {
		t.Fatalf("T = %q", got)
	}
	// 没有登记的编码原样返回，缺少的参数保留占位符。
	if got := Text(EnUS, "demo.unknown", nil); got != "demo.unknown" {
		t.Fatalf("unknown key = %q", got)
	}
	if got := Text(ZhCN, "demo.too_large", Params{"max": 1}); got != "{name}不能超过 1" {
		t.Fatalf("missing param = %q", got)
	}
	if !Has("demo.field") || Has("demo.unknown") {
		t.Fatal("Has does not follow the catalog")
	}
}

// useCatalog 在测试里换一份翻译表，返回恢复原表的函数。
func useCatalog(t *testing.T, c catalog) func() {
	t.Helper()
	previous := loaded.Load()
	loaded.Store(&c)
	return func() { loaded.Store(previous) }
}
