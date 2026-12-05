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

// Internal 是内网、本机和保留地址的归属地：写进日志的是翻译编码，显示时按查看人的语言翻译（i18n.T）。
const Internal = "iplocation.internal"

// Region 是 IP 的归属地：国家、省、市，查不到的部分为空；Internal 表示内网、本机或保留地址。
type Region struct {
	Country  string
	Province string
	City     string
	Internal bool
}

// Lookup 返回 IP 的归属地文字，如“中国 江苏省 南京市”；内网和保留地址返回 Internal（翻译编码），格式错误或查不到时返回空串。
func Lookup(ip string) string {
	return LookupRegion(ip).String()
}

// LookupRegion 返回 IP 的归属地。每次查询新建一个只读的查询器（共用打包的数据），可以并发调用。
func LookupRegion(ip string) Region {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return Region{}
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() {
		return Region{Internal: true}
	}
	version, data := xdb.IPv4, v4Data
	if !addr.Is4() {
		version, data = xdb.IPv6, v6Data
	}
	searcher, err := xdb.NewWithBuffer(version, data)
	if err != nil {
		return Region{}
	}
	raw, err := searcher.Search(addr.String())
	if err != nil {
		return Region{}
	}
	return parseRegion(raw)
}

// parseRegion 解析 ip2region 的“国家|省|市|运营商|代码”：未知记为“0”，保留地址记为“Reserved”。运营商不计入归属地，
// 换运营商不算换地点。
func parseRegion(raw string) Region {
	parts := strings.Split(raw, "|")
	field := func(index int) string {
		if index >= len(parts) {
			return ""
		}
		value := strings.TrimSpace(parts[index])
		if value == "0" {
			return ""
		}
		return value
	}
	if field(0) == "Reserved" {
		return Region{Internal: true}
	}
	return Region{Country: field(0), Province: field(1), City: field(2)}
}

// String 返回“国家 省 市”，省和市相同（直辖市）时只写一次，查不到的部分省略；内网返回“内网”。
func (r Region) String() string {
	if r.Internal {
		return Internal
	}
	names := make([]string, 0, 3)
	for _, part := range []string{r.Country, r.Province, r.City} {
		if part == "" || (len(names) > 0 && names[len(names)-1] == part) {
			continue
		}
		names = append(names, part)
	}
	return strings.Join(names, " ")
}

// Known 表示查到了国家，可以参与新地点判断；内网和查不到的地址不参与。
func (r Region) Known() bool {
	return !r.Internal && r.Country != ""
}

// SameArea 判断两个归属地是否在同一地区：同一个国家的同一个省。城市不参与比较，同一个地方有时只解析到省也不算换地点；
// 一方只解析到国家时只比国家。
func (r Region) SameArea(other Region) bool {
	if r.Country != other.Country {
		return false
	}
	if r.Province == "" || other.Province == "" {
		return true
	}
	return r.Province == other.Province
}
