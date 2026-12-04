package ipallowlist

import "testing"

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
