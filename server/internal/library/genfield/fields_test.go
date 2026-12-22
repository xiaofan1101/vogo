package genfield

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

func TestTimeKeepsCalendarDateAndNormalizesInstant(t *testing.T) {
	value := gtime.New(time.Date(2026, 5, 12, 1, 5, 23, 456000000, time.FixedZone("UTC+8", 8*3600)))
	if got := Time(value, false); got != "2026-05-11T17:05:23.456Z" {
		t.Fatalf("date-time response lost UTC or precision: %s", got)
	}
	if got := Time(value, true); got != "2026-05-12" {
		t.Fatalf("calendar date shifted: %s", got)
	}
}

func TestControlValues(t *testing.T) {
	for _, tc := range []struct{ role, valid, invalid string }{
		{"phone", "13800000000", "1234"}, {"email", "foo@bar.cn", "me@home"},
		{"ip", "2001:db8::1", "10.0.0.256"}, {"idCard", "11010119900101001X", "123a"},
		{"num", "1", "0"}, {"amount", "9007199254740993.12", "2.345"}, {"amount", "12.3400", "12.3450"}, {"color", "#A0bc23", "#ffe"},
	} {
		if !Matches(tc.role, tc.valid) || Matches(tc.role, tc.invalid) || !Matches(tc.role, "") {
			t.Errorf("invalid rule for %s", tc.role)
		}
	}
	for _, value := range []string{"1e4", "01", "0.00001", "12345678901234567", "1/2", "NaN", ".12", ""} {
		if Decimal(value, 20, 4) {
			t.Errorf("accepted %q", value)
		}
	}
	if !Decimal("9007199254740993.1234", 20, 4) || !Decimal("-0.123", 3, 3) || Decimal("1", 3, 3) {
		t.Fatal("precision or scale lost")
	}
}

func TestRichText(t *testing.T) {
	clean, ok := RichText(`<p onmouseover="bad()">你好 &amp; <strong>world</strong></p><script>alert(1)</script><img src="javascript:alert(3)" onerror="bad()"><a href="javascript:alert(2)">link</a>`)
	if !ok || !strings.Contains(clean, "<strong>world</strong>") || strings.ContainsAny(clean, "123") || strings.Contains(clean, "bad") || strings.Contains(clean, "img") || Summary(clean) != "你好 & world link" {
		t.Fatalf("unsafe or incorrect content %q, %q", clean, Summary(clean))
	}
	for _, unsafe := range []string{
		`<p style="text-align: center; position: fixed">x</p>`,
		`<span style="color: url(https://example.com/x)">x</span>`,
		`<span style="color: expression(alert(1))">x</span>`,
		`<mark data-color="x" style="background-image: url(https://example.com/x)">x</mark>`,
		`<img class="other" src="data:text/html;base64,PHNjcmlwdD4=" width="9">`,
		`<code class="language-go onclick">x</code>`,
		`<a target="_top" rel="opener" href="https://example.com">x</a>`,
	} {
		clean, _ := RichText(unsafe)
		for _, bad := range []string{"position", "url(", "expression", "background-image", "text/html", "other", "width", "onclick", "_top", "opener"} {
			if strings.Contains(clean, bad) {
				t.Errorf("%q kept %q: %q", unsafe, bad, clean)
			}
		}
	}
	if _, ok := RichText(strings.Repeat("文", 35000)); ok {
		t.Error("limit measured as characters")
	}
	if _, ok := RichText(strings.Repeat("<script>discard</script>", 5000)); !ok {
		t.Error("limit applied before cleaning")
	}
}

// testdata/editor-documents.txt 由默认编辑器的前端测试生成（web/packages/effects/plugins/src/tiptap/__tests__）。
// 编辑器工具栏能产出的格式，保存后必须原样保留，否则重新打开时格式会无提示地丢失。
func TestRichTextKeepsDefaultEditorOutput(t *testing.T) {
	raw, err := os.ReadFile("testdata/editor-documents.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i, document := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		// bluemonday 重新序列化 style 时不写结尾的分号，编辑器读回后格式相同。
		if clean, ok := RichText(document); !ok || clean != strings.ReplaceAll(document, ";\"", "\"") {
			t.Errorf("document %d changed:\n%s\n%s", i+1, document, clean)
		}
	}
}

func TestJSONSizeIncludesNestedStringsAndUTF8(t *testing.T) {
	// 一个字符串的双引号也计入序列化结果。
	if !ValidJSONSize(strings.Repeat("a", maxJSONBytes-2)) || ValidJSONSize(strings.Repeat("a", maxJSONBytes-1)) || ValidJSONSize(map[string]any{"items": []string{strings.Repeat("文", 35000)}}) {
		t.Fatal("invalid JSON size boundary")
	}
}

func TestJSONNumbersRoundTripThroughBrowser(t *testing.T) {
	for _, v := range []string{"9007199254740993", "-9007199254740992", "0.1234567890123456789", "1e400", "1e-400"} {
		if ValidJSONSize(map[string]any{"lines": []any{json.Number(v)}}) {
			t.Errorf("accepted %s", v)
		}
	}
	for _, v := range []string{"9007199254740991", "-1.2340e-3", "0.1", "-0.00", "2.5e1"} {
		if !ValidJSONSize([]any{json.Number(v), "9007199254740993"}) {
			t.Errorf("rejected %s", v)
		}
	}
}
