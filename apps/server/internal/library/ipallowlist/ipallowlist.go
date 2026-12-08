// Package ipallowlist 解析和匹配 IP 名单（后台登录 IP 白名单、全局 IP 黑名单）：每行一个 IP 地址或 CIDR 网段，
// 可在 # 后写备注。白名单用 Allows（空名单不限制），黑名单用 Contains（空名单不拦截）。
package ipallowlist

import (
	"net/netip"
	"strings"
	"unicode/utf8"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// MaxEntries 是名单最多的行数，避免每个请求都在超长名单里逐条比较。
const MaxEntries = 200

// MaxNoteLength 是每条备注最多的字数，够写「上海办公室」「运维 VPN 出口」这类说明。
const MaxNoteLength = 50

// List 是解析后的名单；零值是空名单，允许所有地址。
type List struct {
	prefixes []netip.Prefix
}

// Parse 解析名单文本：每行「IP 或网段 # 备注」，备注可省略；忽略空行和首尾空白，单个地址按 /32 或 /128 处理。
// 格式错误、只有备注、备注太长、与前面的行重复（网段去掉主机位后相同）时报出行号；报错按编码创建，调用方原样返回给页面。
func Parse(text string) (List, error) {
	prefixes := make([]netip.Prefix, 0)
	seen := make(map[netip.Prefix]int)
	for index, raw := range strings.Split(text, "\n") {
		entry, note, hasNote := strings.Cut(raw, "#")
		line, lineNo := strings.TrimSpace(entry), index+1
		if line == "" {
			if hasNote {
				return List{}, inputerror.Invalid("ip_allowlist.address_missing", i18n.Params{"line": lineNo})
			}
			continue
		}
		if utf8.RuneCountInString(strings.TrimSpace(note)) > MaxNoteLength {
			return List{}, inputerror.Invalid("ip_allowlist.note_too_long", i18n.Params{"line": lineNo, "max": MaxNoteLength})
		}
		prefix, ok := parseEntry(line)
		if !ok {
			return List{}, inputerror.Invalid("ip_allowlist.entry_invalid", i18n.Params{"line": lineNo, "entry": line})
		}
		if first, duplicated := seen[prefix]; duplicated {
			return List{}, inputerror.Invalid("ip_allowlist.entry_duplicated", i18n.Params{"line": lineNo, "first": first, "entry": formatPrefix(prefix)})
		}
		seen[prefix] = lineNo
		prefixes = append(prefixes, prefix)
	}
	if len(prefixes) > MaxEntries {
		return List{}, inputerror.Invalid("ip_allowlist.too_many_entries", i18n.Params{"max": MaxEntries})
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

// Contains 判断地址是否落在名单的某条 IP 或网段里，供黑名单使用：空名单、取不到或格式错误的地址都不命中。
func (l List) Contains(ip string) bool {
	if l.Empty() {
		return false
	}
	return l.Allows(ip)
}

// formatPrefix 单个地址只显示地址本身，网段显示去掉主机位后的写法。
func formatPrefix(prefix netip.Prefix) string {
	if prefix.IsSingleIP() {
		return prefix.Addr().String()
	}
	return prefix.String()
}
