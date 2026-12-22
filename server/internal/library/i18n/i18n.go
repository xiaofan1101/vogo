// Package i18n 翻译后端产生、给人看的文字：接口报错、校验提示、后端定义的名称和说明、写进表里的系统说明。
// 文字用编码表示（如 auth.credentials_invalid），文案登记在 locales/<语言>/<领域>.json，按请求语言渲染。
// 设计见 docs/vogo/design/2026-12-05-server-text-i18n.md。
package i18n

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/text/language"

	"vogo/internal/library/bizctx"
)

// Lang 是支持的界面语言。
type Lang string

const (
	ZhCN Lang = "zh-CN"
	EnUS Lang = "en-US"
	ZhTW Lang = "zh-TW"
	JaJP Lang = "ja-JP"
	KoKR Lang = "ko-KR"
	FrFR Lang = "fr-FR"
	DeDE Lang = "de-DE"
	EsES Lang = "es-ES"
	PtBR Lang = "pt-BR"
	RuRU Lang = "ru-RU"
	ItIT Lang = "it-IT"
	ViVN Lang = "vi-VN"
	ThTH Lang = "th-TH"
	IdID Lang = "id-ID"
	TrTR Lang = "tr-TR"
	ArEG Lang = "ar-EG"
	// Default 是没有请求语言时（后台任务、没带 Accept-Language 的调用方）使用的语言。
	Default = ZhCN
)

// Languages 是全部支持的语言，翻译表每种语言一个目录。
var Languages = []Lang{ZhCN, EnUS, ZhTW, JaJP, KoKR, FrFR, DeDE, EsES, PtBR, RuRU, ItIT, ViVN, ThTH, IdID, TrTR, ArEG}

// languageByBase 把 Accept-Language 里的主语言对应到支持的界面语言；中文另按书写体系分简繁。
// 同一主语言的其他地区（如 es-MX、pt-PT、ar-SA）也用这里的译文。
var languageByBase = map[string]Lang{
	"en": EnUS, "ja": JaJP, "ko": KoKR, "fr": FrFR, "de": DeDE, "es": EsES, "pt": PtBR, "ru": RuRU, "it": ItIT,
	"vi": ViVN, "th": ThTH, "id": IdID, "tr": TrTR, "ar": ArEG,
}

// Params 是文案里 {name} 占位符的取值。取值是 Message 时按同一语言翻译后代入。
type Params map[string]any

// Message 是一段待翻译的文字：编码和参数。
type Message struct {
	Key    string
	Params Params
}

// M 创建一段待翻译的文字，用作另一段文字的参数或写进表里之后再渲染。
func M(key string, params ...Params) Message {
	return Message{Key: key, Params: Merge(params...)}
}

// Merge 合并多组参数，后面的覆盖前面的；没有参数时返回 nil。
func Merge(params ...Params) Params {
	var merged Params
	for _, group := range params {
		for name, value := range group {
			if merged == nil {
				merged = Params{}
			}
			merged[name] = value
		}
	}
	return merged
}

var placeholderPattern = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9_]*)\}`)

// ParseAcceptLanguage 按 Accept-Language 判定界面语言：按权重从高到低取第一个支持的语言；中文按书写体系分简繁
// （zh-TW、zh-HK、zh-MO、zh-Hant 是繁体）。没有请求头或无法解析时用默认语言，都不支持时用英文。
func ParseAcceptLanguage(header string) Lang {
	if strings.TrimSpace(header) == "" {
		return Default
	}
	tags, _, err := language.ParseAcceptLanguage(header)
	if err != nil || len(tags) == 0 {
		return Default
	}
	for _, tag := range tags {
		if lang, ok := supportedLanguage(tag); ok {
			return lang
		}
	}
	return EnUS
}

func supportedLanguage(tag language.Tag) (Lang, bool) {
	base, _ := tag.Base()
	if base.String() == "zh" {
		if script, _ := tag.Script(); script.String() == "Hant" {
			return ZhTW, true
		}
		return ZhCN, true
	}
	lang, ok := languageByBase[base.String()]
	return lang, ok
}

// IsChinese 判断是不是中文界面（简体或繁体）。
func IsChinese(lang Lang) bool {
	return lang == ZhCN || lang == ZhTW
}

// FromContext 返回请求的界面语言；没有请求语言时返回默认语言。
func FromContext(ctx context.Context) Lang {
	return normalize(Lang(bizctx.Language(ctx)))
}

func normalize(lang Lang) Lang {
	for _, supported := range Languages {
		if lang == supported {
			return lang
		}
	}
	return Default
}

// Has 判断编码是否登记在翻译表里。
func Has(key string) bool {
	_, ok := currentCatalog()[Default][key]
	return ok
}

// T 按请求语言渲染文字。
func T(ctx context.Context, key string, params Params) string {
	return Text(FromContext(ctx), key, params)
}

// Render 按请求语言渲染一段待翻译的文字。
func Render(ctx context.Context, message Message) string {
	return Text(FromContext(ctx), message.Key, message.Params)
}

// Text 按指定语言渲染文字。没有登记的编码原样返回；缺少的参数保留占位符。
func Text(lang Lang, key string, params Params) string {
	lang = normalize(lang)
	template, ok := currentCatalog()[lang][key]
	if !ok {
		return key
	}
	return placeholderPattern.ReplaceAllStringFunc(template, func(token string) string {
		value, ok := params[token[1:len(token)-1]]
		if !ok {
			return token
		}
		return renderValue(lang, value)
	})
}

// List 是一组文字，渲染时按语言用分隔符连接（中文「；」，日文「、」，阿拉伯文「؛ 」，其他语言「; 」），元素可以是 Message。
type List []any

var listSeparators = map[Lang]string{ZhCN: "；", ZhTW: "；", JaJP: "、", ArEG: "؛ "}

const defaultListSeparator = "; "

func listSeparator(lang Lang) string {
	if separator, ok := listSeparators[lang]; ok {
		return separator
	}
	return defaultListSeparator
}

func renderValue(lang Lang, value any) string {
	switch typed := value.(type) {
	case Message:
		return Text(lang, typed.Key, typed.Params)
	case List:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := renderValue(lang, item); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, listSeparator(lang))
	case string:
		// 参数是内置数据的名称（如角色名）时，按同一语言换成译文。
		return SeedText(lang, typed)
	default:
		return fmt.Sprint(value)
	}
}

// Pick 从数据里存的中英文两份文字里按请求语言选一份：中文界面（简繁）用中文；其他语言有英文时用英文，否则用中文。
// 用于用户填写的双语数据。
func Pick(ctx context.Context, zh, en string) string {
	if !IsChinese(FromContext(ctx)) && strings.TrimSpace(en) != "" {
		return en
	}
	return zh
}
