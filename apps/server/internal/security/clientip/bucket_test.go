package clientip

import "testing"

// 限流和失败锁定按来源计数：IPv6 聚合到 /64，IPv4 和无法解析的值不变。
func TestBucketAggregatesIPv6By64AndKeepsIPv4(t *testing.T) {
	cases := []struct{ ip, want string }{
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"2001:db8:1:2::9", "2001:db8:1:2::/64"},
		{"2001:DB8:1:2:ffff:ffff:ffff:ffff", "2001:db8:1:2::/64"},
		{"2001:db8:1:3::1", "2001:db8:1:3::/64"},
		{"203.0.113.5", "203.0.113.5"},
		{"::ffff:203.0.113.5", "::ffff:203.0.113.5"},
		{"", ""},
		{"unknown", "unknown"},
	}
	for _, tc := range cases {
		if got := Bucket(tc.ip); got != tc.want {
			t.Errorf("Bucket(%q) = %q, want %q", tc.ip, got, tc.want)
		}
	}
}

func TestIPv6PrefixOnlyMatchesIPv6Addresses(t *testing.T) {
	if prefix, ok := IPv6Prefix("2001:db8::1"); !ok || prefix != "2001:db8::/64" {
		t.Fatalf("an IPv6 address must map to its /64, got %q %v", prefix, ok)
	}
	for _, ip := range []string{"203.0.113.5", "::ffff:203.0.113.5", "", "2001:db8::/64", "fe80::1%eth0"} {
		if prefix, ok := IPv6Prefix(ip); ok {
			t.Errorf("IPv6Prefix(%q) must not match, got %q", ip, prefix)
		}
	}
}
