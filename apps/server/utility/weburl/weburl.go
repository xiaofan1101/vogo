// Package weburl 校验会被后台页面当作链接打开的地址。
package weburl

import (
	"net/url"
	"strings"

	"vogo/internal/library/inputerror"
)

// Validate 只接受 http 或 https 开头、带主机名的完整地址，空值放行。javascript:、data: 等协议和
// 协议相对地址（//host）都会被拒绝，避免存进库的链接在后台页面里执行脚本或跳到意料之外的位置。
// key 是地址不合格时的整句提示编码，由调用方按字段登记（如 menu.link_url_invalid）。
func Validate(value, key string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	address, err := url.Parse(value)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return inputerror.Invalid(key)
	}
	return nil
}
