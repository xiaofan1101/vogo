package phone

import "testing"

// 手机号只接受 ASCII 数字：全角等其他数字能通过校验，但脱敏和哈希只保留 ASCII 数字，记录里的号码会和实际收件号码对不上。
func TestValidateOptionalPhoneAcceptsOnlyASCIIDigits(t *testing.T) {
	for _, phone := range []string{"13800138000", "+86 138-0013-8000", "(010) 1234567"} {
		if err := ValidateOptionalPhone(phone); err != nil {
			t.Fatalf("%q was rejected: %v", phone, err)
		}
	}
	for _, phone := range []string{"1380013８０００", "١٣٨٠٠١٣٨٠٠٠", "138001380०0"} {
		if err := ValidateOptionalPhone(phone); err == nil {
			t.Fatalf("%q with non-ASCII digits was accepted", phone)
		}
	}
}
