// Package ipallowlist 解析和匹配后台登录 IP 白名单：每行一个 IP 地址或 CIDR 网段，空名单表示不限制。
package ipallowlist

import (
	"fmt"
	"net/netip"
	"strings"
)

// MaxEntries 是名单最多的行数，避免每个请求都在超长名单里逐条比较。
const MaxEntries = 200

// List 是解析后的名单；零值是空名单，允许所有地址。
type List struct {
	prefixes []netip.Prefix
}

// Parse 解析名单文本：忽略空行和行首尾空白，单个地址按 /32 或 /128 处理；任一行格式错误时报出行号。
func Parse(text string) (List, error) {
	prefixes := make([]netip.Prefix, 0)
	for index, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		prefix, ok := parseEntry(line)
		if !ok {
			return List{}, fmt.Errorf("第 %d 行不是有效的 IP 或网段：%s", index+1, line)
		}
		prefixes = append(prefixes, prefix)
	}
	if len(prefixes) > MaxEntries {
		return List{}, fmt.Errorf("最多填写 %d 个 IP 或网段", MaxEntries)
	}
	return List{prefixes: prefixes}, nil
}

func parseEntry(line string) (netip.Prefix, bool) {
	if strings.Contains(line, "/") {
		prefix, err := netip.ParsePrefix(line)
		if err != nil {
			return netip.Prefix{}, false
		}
		return normalizePrefix(prefix), true
	}
	addr, err := netip.ParseAddr(line)
	if err != nil {
		return netip.Prefix{}, false
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), true
}

// normalizePrefix 把 IPv4 映射的 IPv6 网段换成 IPv4 网段，并去掉主机位，便于与 Unmap 后的地址比较。
func normalizePrefix(prefix netip.Prefix) netip.Prefix {
	addr := prefix.Addr()
	bits := prefix.Bits()
	if addr.Is4In6() && bits >= 96 {
		return netip.PrefixFrom(addr.Unmap(), bits-96).Masked()
	}
	return prefix.Masked()
}

// Empty 表示名单为空，不限制任何地址。
func (l List) Empty() bool {
	return len(l.prefixes) == 0
}

// Allows 判断地址是否在名单里；空名单允许所有地址，非空名单拒绝取不到或格式错误的地址。
func (l List) Allows(ip string) bool {
	if l.Empty() {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range l.prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
