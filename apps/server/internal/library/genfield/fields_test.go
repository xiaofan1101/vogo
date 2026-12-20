package genfield

import (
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
	clean, ok := RichText(`<p onmouseover="bad()">你好 &amp; <strong>world</strong></p><script>alert(1)</script><img src="https://example.com/a"><a href="javascript:alert(2)">link</a>`)
	if !ok || !strings.Contains(clean, "<strong>world</strong>") || strings.ContainsAny(clean, "12") || strings.Contains(clean, "bad") || strings.Contains(clean, "img") || Summary(clean) != "你好 & world link" {
		t.Fatalf("unsafe or incorrect content %q, %q", clean, Summary(clean))
	}
	if _, ok := RichText(strings.Repeat("文", 35000)); ok {
		t.Error("limit measured as characters")
	}
	if _, ok := RichText(strings.Repeat("<script>discard</script>", 5000)); !ok {
		t.Error("limit applied before cleaning")
	}
}

func TestJSONSizeIncludesNestedStringsAndUTF8(t *testing.T) {
	// 一个字符串的双引号也计入序列化结果。
	if !ValidJSONSize(strings.Repeat("a", maxJSONBytes-2)) || ValidJSONSize(strings.Repeat("a", maxJSONBytes-1)) || ValidJSONSize(map[string]any{"items": []string{strings.Repeat("文", 35000)}}) {
		t.Fatal("invalid JSON size boundary")
	}
}
