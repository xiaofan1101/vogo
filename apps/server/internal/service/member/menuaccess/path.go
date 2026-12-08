package menuaccess

import (
	"net/url"
	"strings"
	"vogo/internal/library/inputerror"
)

// MemberOperationInputError 创建会员运营功能的参数报错；key 是翻译表里的编码。
func MemberOperationInputError(key string) error {
	return inputerror.Invalid(key)
}

func ValidateMemberMenuPath(path string, external bool) error {
	path = strings.TrimSpace(path)
	if external {
		parsed, err := url.Parse(path)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
			return MemberOperationInputError("member.menu_external_https_only")
		}
		return nil
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\r\n") {
		return MemberOperationInputError("member.menu_internal_path_invalid")
	}
	return nil
}
