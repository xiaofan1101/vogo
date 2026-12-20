package identity

import (
	"strings"
	"testing"

	"vogo/internal/library/directory"
)

// 同一目录账号的全角半角、兼容字符、组合附加符和大小写写法规范化成同一个名字；看不见的字符、超长名字直接拒绝。
func TestNormalizeIdentityLoginName(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
	}{
		{"case and spaces", "  Alice.Wang ", "alice.wang"},
		{"fullwidth", "ＡＬＩＣＥ０１", "alice01"},
		{"ideographic space trimmed", "　alice　", "alice"},
		{"combining accent composed", "josé", "josé"},
		{"compatibility ligature", "ﬁnance", "finance"},
		{"multibyte at limit", strings.Repeat("张", identityLoginNameMaxRunes), strings.Repeat("张", identityLoginNameMaxRunes)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := normalizeIdentityLoginName(tc.raw)
			if !ok || got != tc.want {
				t.Fatalf("normalize %q = %q, %v; want %q", tc.raw, got, ok, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name, raw string
	}{
		{"empty", "   "},
		{"control character", "ali\x00ce"},
		{"tab inside", "ali\tce"},
		{"zero width space", "ali\u200bce"},
		{"zero width joiner", "ali\u200dce"},
		{"bidi override", "ali\u202ece"},
		{"soft hyphen", "ali\u00adce"},
		{"invalid utf8", "ali\xffce"},
		{"too long", strings.Repeat("a", identityLoginNameMaxRunes+1)},
		// 兼容分解会把一个字符展开成多个，展开后超长同样拒绝，否则失败记录写不进日志。
		{"too long after expansion", strings.Repeat("ﷺ", 4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := normalizeIdentityLoginName(tc.raw); ok {
				t.Fatalf("normalize %q must be rejected, got %q", tc.raw, got)
			}
		})
	}
}

// 目录找到账号条目后，失败记在条目的登录名上；没有条目时记在规范化后的输入上。
func TestIdentityFailureRecordNameFollowsTheDirectoryEntry(t *testing.T) {
	if got := identityFailureRecordName("alice", directory.User{}); got != "alice" {
		t.Fatalf("without an entry the typed name must be used, got %q", got)
	}
	if got := identityFailureRecordName("alice", directory.User{ID: "guid", Username: "Alice.Wang"}); got != "alice.wang" {
		t.Fatalf("a found entry must record under its own login name, got %q", got)
	}
	if got := identityFailureRecordName("alice", directory.User{ID: "guid", Username: "bad\u200bname"}); got != "alice" {
		t.Fatalf("an entry name that cannot be normalized must fall back to the typed name, got %q", got)
	}
}
