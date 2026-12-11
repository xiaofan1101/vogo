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
		"zh":                               ZhCN,
		"zh-Hans-HK":                       ZhCN,
		"zh-SG":                            ZhCN,
		"zh-TW,zh;q=0.9":                   ZhTW,
		"zh-HK":                            ZhTW,
		"zh-MO":                            ZhTW,
		"zh-Hant":                          ZhTW,
		"en-US":                            EnUS,
		"en-GB,en;q=0.9,zh-CN;q=0.8":       EnUS,
		"zh-CN;q=0.5,en;q=0.9":             EnUS,
		"ja-JP,ja;q=0.9":                   JaJP,
		"ja":                               JaJP,
		"ko-KR":                            KoKR,
		"fr-CA,fr;q=0.9":                   FrFR,
		"de-AT":                            DeDE,
		"nl-NL,de;q=0.8,en;q=0.5":          DeDE,
		"es-MX":                            EsES,
		"pt-PT,pt;q=0.9":                   PtBR,
		"ru":                               RuRU,
		"it-CH":                            ItIT,
		"vi-VN":                            ViVN,
		"th":                               ThTH,
		"id-ID":                            IdID,
		"in":                               IdID,
		"tr":                               TrTR,
		"ar-SA,ar;q=0.9":                   ArEG,
		"nl-NL,pl;q=0.9":                   EnUS,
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

// 用户填写的双语数据：两种中文界面都看中文，其他语言看英文，没有英文时看中文。
func TestPickChoosesChineseForChineseScriptsAndEnglishOtherwise(t *testing.T) {
	cases := map[Lang]string{ZhCN: "中文", ZhTW: "中文", EnUS: "English", JaJP: "English", DeDE: "English"}
	for lang, want := range cases {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
		if got := Pick(ctx, "中文", "English"); got != want {
			t.Errorf("Pick in %s = %q, want %q", lang, got, want)
		}
		if got := Pick(ctx, "中文", " "); got != "中文" {
			t.Errorf("Pick in %s without English = %q, want Chinese", lang, got)
		}
	}
}

func TestListSeparatorFollowsTheLanguage(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.list": "{items}"}, ZhTW: {"demo.list": "{items}"}, JaJP: {"demo.list": "{items}"},
		FrFR: {"demo.list": "{items}"}, ArEG: {"demo.list": "{items}"},
	})
	defer restore()

	params := Params{"items": List{"a", "b"}}
	cases := map[Lang]string{ZhCN: "a；b", ZhTW: "a；b", JaJP: "a、b", FrFR: "a; b", ArEG: "a؛ b"}
	for lang, want := range cases {
		if got := Text(lang, "demo.list", params); got != want {
			t.Errorf("%s list = %q, want %q", lang, got, want)
		}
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
