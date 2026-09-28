package phone

import (
	"strings"
	"unicode"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

func ValidateOptionalPhone(phone string) error {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return nil
	}
	runes := []rune(phone)
	if len(runes) < 6 || len(runes) > 32 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "手机号长度必须为6到32位")
	}
	for _, value := range runes {
		if !unicode.IsDigit(value) && !strings.ContainsRune("+() -", value) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "手机号格式不正确")
		}
	}
	return nil
}
