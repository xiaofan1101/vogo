package runmode

import "testing"

// GF_GMODE 的 product、production 两种写法都按生产模式处理；各处生产检查共用这一个判断，
// 否则只认其中一种写法的检查会被另一种写法绕过。
func TestIsProductAcceptsBothSpellings(t *testing.T) {
	for mode, want := range map[string]bool{
		"product":      true,
		"production":   true,
		" Production ": true,
		"PRODUCT":      true,
		"develop":      false,
		"testing":      false,
		"staging":      false,
		"":             false,
	} {
		if got := IsProduct(mode); got != want {
			t.Errorf("IsProduct(%q) = %v, want %v", mode, got, want)
		}
	}
}
