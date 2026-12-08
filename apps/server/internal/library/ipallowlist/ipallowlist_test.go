package ipallowlist

import (
	"strings"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 名单每行一个 IP 或网段；空名单不限制；IPv4 映射的 IPv6 地址按 IPv4 比较；格式错误的行报出行号。
func TestParseAndAllow(t *testing.T) {
	list, err := Parse("203.0.113.0/24\n\n  198.51.100.7  \n2001:db8::/32\n")
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]bool{
		"203.0.113.9":        true,
		"198.51.100.7":       true,
		"198.51.100.8":       false,
		"::ffff:203.0.113.1": true,
		"2001:db8::1":        true,
		"2001:db9::1":        false,
		"":                   false,
		"not-an-ip":          false,
	} {
		if got := list.Allows(ip); got != want {
			t.Errorf("Allows(%q) = %v, want %v", ip, got, want)
		}
	}
	empty, err := Parse("  \n")
	if err != nil || !empty.Empty() || !empty.Allows("192.0.2.1") {
		t.Fatalf("an empty list must allow every address, got %v %v", empty, err)
	}
	if _, err := Parse("203.0.113.0/24\n10.0.0.300\n"); err == nil || err.Error() != "第 2 行不是有效的 IP 或网段：10.0.0.300" {
		t.Fatalf("invalid line must be reported with its number, got %v", err)
	}
}

// 每条可以在 # 后面写备注；只有备注没有 IP、备注太长、同一个 IP 或网段写了两次，都报出行号。
func TestParseNotes(t *testing.T) {
	list, err := Parse("203.0.113.0/24 # 上海办公室\n198.51.100.7#VPN 出口\n")
	if err != nil {
		t.Fatal(err)
	}
	if !list.Allows("203.0.113.5") || !list.Allows("198.51.100.7") {
		t.Fatal("entries with notes must still be matched")
	}
	longNote := "203.0.113.0/24 # " + strings.Repeat("备", MaxNoteLength+1)
	for text, want := range map[string]string{
		"203.0.113.0/24\n # 只有备注": "第 2 行缺少 IP 或网段",
		longNote:                  "第 1 行的备注不能超过 50 个字",
		"203.0.113.0/24\n203.0.113.9/24 # 同一个网段": "第 2 行与第 1 行重复：203.0.113.0/24",
		"198.51.100.7\n198.51.100.7 # 又写了一次":     "第 2 行与第 1 行重复：198.51.100.7",
	} {
		if _, err := Parse(text); err == nil || err.Error() != want {
			t.Errorf("Parse(%q) error = %v, want %q", text, err, want)
		}
	}
	if _, err := Parse("203.0.113.0/24 # " + strings.Repeat("备", MaxNoteLength)); err != nil {
		t.Fatalf("a note of exactly %d characters must be accepted: %v", MaxNoteLength, err)
	}
}

// 与后台页面 ip-allowlist.test.ts 用同一组写法：页面认为有效的服务端也接受，页面认为无效的服务端也拒绝。
func TestParseAcceptsTheSameAddressFormsAsTheAdminPage(t *testing.T) {
	for _, valid := range []string{"192.0.2.1", "0.0.0.0/0", "2001:db8::1", "2001:db8::/32", "::/0", "::ffff:198.51.100.1"} {
		if _, err := Parse(valid); err != nil {
			t.Errorf("Parse(%q) = %v, want accepted", valid, err)
		}
	}
	for _, invalid := range []string{"192.0.2", "192.0.2.01", "192.0.2.1/33", "192.0.2.1/", "2001:db8:::1", "host.example.com", "1.2.3.4 5", "2001:DB8::1/129"} {
		if _, err := Parse(invalid); err == nil {
			t.Errorf("Parse(%q) accepted, want rejected", invalid)
		}
	}
	if _, err := Parse("203.0.113.0/24\n::ffff:203.0.113.1/120"); err == nil {
		t.Error("an IPv4-mapped IPv6 network covering the same IPv4 network must count as a duplicate")
	}
}

// 报错按编码创建，保存配置时原样返回给页面：行号、填写的内容作为参数，英文界面看到英文。
func TestParseErrorsAreKeyedForTheRequestLanguage(t *testing.T) {
	for text, want := range map[string]struct{ key, english string }{
		"192.0.2.1\n # 只有备注":             {"ip_allowlist.address_missing", "Line 2 is missing an IP address or network."},
		"10.0.0.300":                     {"ip_allowlist.entry_invalid", "Line 1 is not a valid IP address or network: 10.0.0.300"},
		"203.0.113.0/24\n203.0.113.9/24": {"ip_allowlist.entry_duplicated", "Line 2 duplicates line 1: 203.0.113.0/24"},
	} {
		_, err := Parse(text)
		message, ok := inputerror.Message(err)
		if !ok || message.Key != want.key {
			t.Fatalf("Parse(%q) error = %v, want the keyed error %s", text, err, want.key)
		}
		if got := i18n.Text(i18n.EnUS, message.Key, message.Params); got != want.english {
			t.Errorf("Parse(%q) English = %q, want %q", text, got, want.english)
		}
	}
}

// 黑名单用 Contains：地址落在任一条 IP 或网段里才算命中；空名单、取不到或格式错误的地址都不命中（不能因此拦掉所有人）。
// IPv4 映射的 IPv6 地址按 IPv4 比较。
func TestContainsMatchesOnlyListedAddresses(t *testing.T) {
	list, err := Parse("203.0.113.0/24 # 扫描器\n2001:db8::1")
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]bool{
		"203.0.113.9": true, "::ffff:203.0.113.9": true, "2001:db8::1": true,
		"198.51.100.1": false, "2001:db8::2": false, "": false, "not-an-ip": false,
	} {
		if got := list.Contains(ip); got != want {
			t.Errorf("Contains(%q) = %v, want %v", ip, got, want)
		}
	}
	if (List{}).Contains("203.0.113.9") {
		t.Error("an empty list must not match any address")
	}
}
