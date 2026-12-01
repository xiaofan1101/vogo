// Package weburl 校验会被后台页面当作链接打开的地址。
package weburl

import (
	"net/url"
	"strings"

	"vogo/internal/inputerror"
)

// Validate 只接受 http 或 https 开头、带主机名的完整地址，空值放行。javascript:、data: 等协议和
// 协议相对地址（//host）都会被拒绝，避免存进库的链接在后台页面里执行脚本或跳到意料之外的位置。
func Validate(value, label string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	address, err := url.Parse(value)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return inputerror.Invalid(label + "必须是 http 或 https 开头的完整地址")
	}
	return nil
}
