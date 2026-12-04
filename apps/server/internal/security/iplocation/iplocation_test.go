package iplocation

import "testing"

// 归属地按“国家 省 市”返回，运营商不计入；直辖市不重复；IPv4、IPv6 都能解析；内网、本机和保留地址返回“内网”；无效输入返回空串。
func TestLookup(t *testing.T) {
	for ip, want := range map[string]string{
		"114.114.114.114":                        "中国 江苏省 南京市",
		"36.112.0.1":                             "中国 北京市",
		"8.8.8.8":                                "United States California Mountain View",
		"::ffff:223.5.5.5":                       "中国 浙江省 杭州市",
		"192.168.1.10":                           Internal,
		"127.0.0.1":                              Internal,
		"240e:3b7:3272:d8d0:db09:c067:8d59:539e": "中国 广东省 深圳市",
		"2409:8a1e:6a50::1":                      "中国 上海市",
		"2001:4860:4860::8888":                   "United States Florida Miami",
		"fd00::1":                                Internal,
		"2001:db8::1":                            Internal,
		"":                                       "",
		"not-an-ip":                              "",
	} {
		if got := Lookup(ip); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", ip, got, want)
		}
	}
}
