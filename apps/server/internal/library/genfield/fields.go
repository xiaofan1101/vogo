// Package genfield 为生成模块提供统一的字段校验、富文本清洗和返回值格式。
package genfield

import (
	"errors"
	"fmt"
	"html"
	"math/big"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"
	"github.com/microcosm-cc/bluemonday"

	"vogo/internal/library/inputerror"
)

var patterns = map[string]*regexp.Regexp{
	"phone":  regexp.MustCompile(`^1[3-9][0-9]{9}$`),
	"email":  regexp.MustCompile(`^[^[:space:]@]+@[^[:space:]@]+[.][^[:space:]@]+$`),
	"idCard": regexp.MustCompile(`^[0-9]{15}([0-9]{2}[0-9Xx])?$`),
	"num":    regexp.MustCompile(`^[1-9][0-9]*$`),
	// PostgreSQL 会把金额补齐到列的小数位数，第三位起只允许补齐的零。
	"amount": regexp.MustCompile(`^[0-9]+([.][0-9]{1,2}0*)?$`),
	"color":  regexp.MustCompile(`^\x23[0-9a-fA-F]{6}$`),
}

// Pattern 同时用于生成请求的 v 标签。色值前缀用转义表示，避免与标签的消息分隔符冲突。
func Pattern(role string) string {
	if re := patterns[role]; re != nil {
		return re.String()
	}
	return ""
}

func Matches(role string, value any) bool {
	text := fmt.Sprint(value)
	if text == "" {
		return true
	}
	if role == "ip" {
		return net.ParseIP(text) != nil
	}
	re := patterns[role]
	return re != nil && re.MatchString(text)
}

var decimal = regexp.MustCompile(`^-?(0|[1-9][0-9]*)([.][0-9]+)?$`)

// Decimal 在交给 PostgreSQL 之前检查整数和小数位数，不让数据库静默舍入。
func Decimal(value string, precision, scale int) bool {
	if len(value) > precision+3 || !decimal.MatchString(value) {
		return false
	}
	whole, frac, _ := strings.Cut(strings.TrimPrefix(value, "-"), ".")
	return len(strings.TrimLeft(whole, "0")) <= precision-scale && len(frac) <= scale
}

// DecimalValue 选填小数清空时显式写 NULL，避免 ORM 省略字段，或传给 PostgreSQL 一个空串。
func DecimalValue(value string) any {
	if value == "" {
		return gdb.Raw("NULL")
	}
	return value
}

func Within(value any, min, max string) bool {
	v, ok := new(big.Rat).SetString(fmt.Sprint(value))
	if !ok {
		return false
	}
	if min != "" {
		bound, ok := new(big.Rat).SetString(min)
		if !ok || v.Cmp(bound) < 0 {
			return false
		}
	}
	if max != "" {
		bound, ok := new(big.Rat).SetString(max)
		if !ok || v.Cmp(bound) > 0 {
			return false
		}
	}
	return true
}

func Time(value *gtime.Time, dateOnly bool) string {
	if value == nil {
		return ""
	}
	if dateOnly {
		return value.Format("Y-m-d")
	}
	return value.Time.UTC().Format(time.RFC3339Nano)
}

// UniqueError 只转换本表已核验的索引，不向调用方暴露数据库错误详情。
func UniqueError(err error, table string, indexes map[string]string) error {
	var conflict *pq.Error
	if errors.As(err, &conflict) && conflict.Code == "23505" && conflict.Table == table {
		if key := indexes[conflict.Constraint]; key != "" {
			return inputerror.Invalid(key)
		}
	}
	return err
}

// editorColor 是默认编辑器调色板（主题变量和 hsl 预设，可带透明度）与粘贴内容常见的颜色写法。
var editorColor = regexp.MustCompile(`^(?:#[0-9a-fA-F]{3,8}` +
	`|rgba?\(\d{1,3}, ?\d{1,3}, ?\d{1,3}(?:, ?(?:0|1|0?\.\d{1,3}))?\)` +
	`|hsla?\((?:var\(--[a-z0-9-]{1,32}\)|\d{1,3}(?:\.\d{1,3})? \d{1,3}(?:\.\d{1,3})?% \d{1,3}(?:\.\d{1,3})?%)(?: / (?:0|1|0?\.\d{1,3}))?\))$`)

var (
	// editorPolicy 保留默认编辑器（@vben/plugins/tiptap）工具栏能产出的全部格式，前后端由
	// testdata/editor-documents.txt 对齐。样式只放行对齐和颜色，链接只放行 http、https、mailto、tel，
	// 图片只放行 http、https 外链和 base64 图片。
	editorPolicy = func() *bluemonday.Policy {
		p := bluemonday.NewPolicy()
		p.AllowElements("p", "br", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "ul", "ol", "li", "strong", "em", "s", "u", "code", "pre", "hr", "sub", "sup", "mark", "span")
		p.AllowStyles("text-align").MatchingEnum("left", "center", "right", "justify").OnElements("p", "h1", "h2", "h3", "h4", "h5", "h6")
		p.AllowStyles("color").Matching(editorColor).OnElements("span")
		p.AllowStyles("background-color").Matching(editorColor).OnElements("mark")
		p.AllowStyles("color").MatchingEnum("inherit").OnElements("mark")
		p.AllowAttrs("data-color").Matching(editorColor).OnElements("mark")
		p.AllowAttrs("start").Matching(regexp.MustCompile(`^[0-9]{1,9}$`)).OnElements("ol")
		p.AllowAttrs("class").Matching(regexp.MustCompile(`^language-[A-Za-z0-9_+#.-]{1,32}$`)).OnElements("code")
		p.AllowAttrs("href").OnElements("a")
		p.AllowAttrs("target").Matching(regexp.MustCompile(`^_blank$`)).OnElements("a")
		p.AllowAttrs("rel").Matching(regexp.MustCompile(`^noopener noreferrer nofollow$`)).OnElements("a")
		p.AllowAttrs("src").OnElements("img")
		p.AllowAttrs("class").Matching(regexp.MustCompile(`^vben-tiptap__image$`)).OnElements("img")
		p.AllowAttrs("alt", "title").Matching(bluemonday.Paragraph).OnElements("img")
		p.AllowURLSchemes("http", "https", "mailto", "tel")
		p.AllowDataURIImages()
		p.RequireParseableURLs(true)
		p.RequireNoFollowOnLinks(true)
		return p
	}()
	plainPolicy = bluemonday.StrictPolicy()
	blockEnd    = regexp.MustCompile(`(?i)</(?:p|li|h[1-6]|blockquote|pre)>|<br\s*/?>`)
)

func RichText(raw string) (string, bool) {
	clean := editorPolicy.Sanitize(raw)
	return clean, len(clean) <= 100*1024
}

func Summary(value string) string {
	text := html.UnescapeString(plainPolicy.Sanitize(blockEnd.ReplaceAllString(value, " ")))
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return text
}
