package clientip

import (
	"net/netip"
	"strings"
)

// ipv6CountingBits 运营商通常把整个 /64 分给一个终端或一户，在其中可以随意换地址；按单个地址计数挡不住。
const ipv6CountingBits = 64

// Bucket 把客户端 IP 归一化为限流和失败锁定的计数来源：IPv6 聚合到所在 /64（CIDR 写法），IPv4 和无法解析的值原样返回。
func Bucket(ip string) string {
	if prefix, ok := IPv6Prefix(ip); ok {
		return prefix
	}
	return ip
}

// IPv6Prefix 返回 IPv6 地址所在 /64 的 CIDR 写法；IPv4、IPv4 映射地址、带区域或无法解析的值返回 false。
func IPv6Prefix(ip string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || !addr.Is6() || addr.Is4In6() || addr.Zone() != "" {
		return "", false
	}
	prefix, err := addr.Prefix(ipv6CountingBits)
	if err != nil {
		return "", false
	}
	return prefix.String(), true
}
