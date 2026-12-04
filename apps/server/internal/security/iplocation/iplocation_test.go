package iplocation

import "testing"

// 归属地按“国家 省 市”返回，运营商不计入；直辖市不重复；内网和本机地址返回“内网”；IPv6 和无效输入返回空串。
func TestLookup(t *testing.T) {
	for ip, want := range map[string]string{
		"114.114.114.114":    "中国 江苏省 南京市",
		"36.112.0.1":         "中国 北京市",
		"8.8.8.8":            "United States California Mountain View",
		"::ffff:223.5.5.5":   "中国 浙江省 杭州市",
		"192.168.1.10":       Internal,
		"127.0.0.1":          Internal,
		"2001:4860:4860::88": "",
		"":                   "",
		"not-an-ip":          "",
	} {
		if got := Lookup(ip); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", ip, got, want)
		}
	}
}
