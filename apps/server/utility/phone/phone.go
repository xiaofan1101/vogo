package phone

import (
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

func ValidateOptionalPhone(phone string) error {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return nil
	}
	runes := []rune(phone)
	if len(runes) < 6 || len(runes) > 32 {
		return inputerror.New(consts.CodeParamInvalid, "validation.phone_length")
	}
	for _, value := range runes {
		// 只接受 ASCII 数字：脱敏和哈希只保留 ASCII 数字，放进全角等其他数字会让记录里的号码和实际收件号码对不上。
		if (value < '0' || value > '9') && !strings.ContainsRune("+() -", value) {
			return inputerror.New(consts.CodeParamInvalid, "common.phone_invalid")
		}
	}
	return nil
}
