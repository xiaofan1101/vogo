package clientip

import (
	"net/netip"
	"strings"
)

const (
	// ipv6CountingBits 运营商通常把整个 /64 分给一个终端或一户，在其中可以随意换地址；按单个地址计数挡不住。
	ipv6CountingBits = 64
	// ipv6NetworkBits 一个站点（一家机构、一户宽带或隧道服务的一个用户）通常拿到整个 /48，里面有 65536 个 /64，
	// 可以免费申请的隧道服务也按 /48 分配：只按 /64 计数时，拿到一个 /48 就能凑出任意多个 IP 桶。
	ipv6NetworkBits = 48
)

// NetworkBucketIPShares 是一个网络桶最多占用的额度，按 IP 桶的倍数计；共享额度（公开凭据总额度、长轮询名额、
// 鉴权失败封禁）在 IP 桶之外再按网络桶限制时使用。
//   - 不按 1 倍：一个站点同时访问同一份公开配置的通常有几个子网（办公网、生产网、测试网各一个 /64），
//     1 倍会让同一站点的不同子网互相挤占；
//   - 4 倍够用：同一站点更多子网、更多实例的部署应改用 Token（不受来源限制）；
//   - 攻击者拿到一个 /48 也只能占 4 个 IP 桶的份额，要占满一份共享额度，需要的 /48 个数是原来 IP 桶个数的 1/4。
//
// IPv4 的网络桶就是 IP 桶本身，额度更大的网络桶上限对 IPv4 不起作用，IPv4 的行为不变。
const NetworkBucketIPShares = 4

// Bucket 把客户端 IP 归一化为限流和失败锁定的计数来源：IPv6 聚合到所在 /64（CIDR 写法），IPv4 和无法解析的值原样返回。
func Bucket(ip string) string {
	if prefix, ok := IPv6Prefix(ip); ok {
		return prefix
	}
	return ip
}

// NetworkBucket 把客户端 IP 归一化为比 Bucket 更粗的网络来源：IPv6 聚合到所在 /48（CIDR 写法），
// IPv4 和无法解析的值与 Bucket 相同、原样返回。
func NetworkBucket(ip string) string {
	if prefix, ok := ipv6PrefixOf(ip, ipv6NetworkBits); ok {
		return prefix
	}
	return ip
}

// IPv6Prefix 返回 IPv6 地址所在 /64 的 CIDR 写法；IPv4、IPv4 映射地址、带区域或无法解析的值返回 false。
func IPv6Prefix(ip string) (string, bool) {
	return ipv6PrefixOf(ip, ipv6CountingBits)
}

// ipv6PrefixOf 返回 IPv6 地址所在 /bits 的 CIDR 写法；IPv4、IPv4 映射地址、带区域或无法解析的值返回 false。
func ipv6PrefixOf(ip string, bits int) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || !addr.Is6() || addr.Is4In6() || addr.Zone() != "" {
		return "", false
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return "", false
	}
	return prefix.String(), true
}
