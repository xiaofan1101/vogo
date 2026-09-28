package menuaccess

import (
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

func MemberOperationInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func ValidateMemberMenuPath(path string, external bool) error {
	path = strings.TrimSpace(path)
	if external {
		parsed, err := url.Parse(path)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
			return MemberOperationInputError("外部会员菜单仅允许 HTTPS 地址")
		}
		return nil
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\r\n") {
		return MemberOperationInputError("内部会员菜单路径格式无效")
	}
	return nil
}
