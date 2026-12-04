// Package iplocation 把 IP 解析成归属地（国家、省、市），数据来自 ip2region 的离线库（Apache-2.0，随程序打包）：
// IPv4 数据约 11MB，IPv6 数据约 37MB。数据要定期手动更新：替换 data 目录里的 xdb 文件，来源和版本记录在 data/README.md。
package iplocation

import (
	_ "embed"
	"net/netip"
	"strings"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

//go:embed data/ip2region_v4.xdb
var v4Data []byte

//go:embed data/ip2region_v6.xdb
var v6Data []byte

// Internal 是内网、本机和保留地址的归属地。
const Internal = "内网"

// Lookup 返回 IP 的归属地，如“中国 江苏省 南京市”；内网和保留地址返回“内网”，格式错误或查不到时返回空串。
// 每次查询新建一个只读的查询器（共用打包的数据），可以并发调用。
func Lookup(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() {
		return Internal
	}
	version, data := xdb.IPv4, v4Data
	if !addr.Is4() {
		version, data = xdb.IPv6, v6Data
	}
	searcher, err := xdb.NewWithBuffer(version, data)
	if err != nil {
		return ""
	}
	region, err := searcher.Search(addr.String())
	if err != nil {
		return ""
	}
	return formatRegion(region)
}

// formatRegion 把 ip2region 的“国家|省|市|运营商|代码”换成“国家 省 市”：去掉未知（0）和与上一级相同的部分，
// 保留地址记为“内网”。运营商不计入归属地，换运营商不算换地点。
func formatRegion(region string) string {
	parts := strings.Split(region, "|")
	if len(parts) > 0 && parts[0] == "Reserved" {
		return Internal
	}
	names := make([]string, 0, 3)
	for index, part := range parts {
		if index >= 3 {
			break
		}
		part = strings.TrimSpace(part)
		if part == "" || part == "0" || (len(names) > 0 && names[len(names)-1] == part) {
			continue
		}
		names = append(names, part)
	}
	return strings.Join(names, " ")
}
