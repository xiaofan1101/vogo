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

// 判断新地点按「国家 + 省」比较：同省不同城市、同一个地方有时只解析到省，都算同一地区；换省或换国家才算不同。
// 一方只解析到国家时只比国家；内网和查不到的地址不参与比较。
func TestRegionSameArea(t *testing.T) {
	nanjing := LookupRegion("114.114.114.114")
	for ip, same := range map[string]bool{
		"114.217.110.86": true,  // 江苏 苏州
		"36.152.194.218": true,  // 江苏，只到省
		"202.96.128.86":  false, // 广东 广州
		"8.8.8.8":        false, // 美国
	} {
		if got := nanjing.SameArea(LookupRegion(ip)); got != same {
			t.Errorf("南京 vs %s (%s): SameArea=%v, want %v", ip, LookupRegion(ip), got, same)
		}
	}
	if LookupRegion("110.140.197.70").SameArea(LookupRegion("210.8.37.65")) {
		t.Error("Sydney (New South Wales) and Queensland are different provinces")
	}
	if !(Region{Country: "中国"}).SameArea(nanjing) {
		t.Error("a country-only result must match the same country")
	}
	if LookupRegion("192.168.1.1").Known() || LookupRegion("bad").Known() || !nanjing.Known() {
		t.Error("internal and unknown addresses must not take part in the comparison")
	}
	if nanjing.String() != "中国 江苏省 南京市" || LookupRegion("36.112.0.1").String() != "中国 北京市" {
		t.Errorf("display text changed: %q %q", nanjing.String(), LookupRegion("36.112.0.1").String())
	}
}
