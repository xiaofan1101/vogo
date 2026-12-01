package phone

import (
	"strings"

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
		// 只接受 ASCII 数字：脱敏和哈希只保留 ASCII 数字，放进全角等其他数字会让记录里的号码和实际收件号码对不上。
		if (value < '0' || value > '9') && !strings.ContainsRune("+() -", value) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "手机号格式不正确")
		}
	}
	return nil
}
