package receiver

import "testing"

// 脱敏写法与语言无关：中文、英文界面看到的都是同一串，业务队列按它原样搜索。
func TestMaskMonitorReceiverIsLanguageNeutral(t *testing.T) {
	for receiver, want := range map[string]string{
		"1234567890":                       "ID ***7890",
		"12":                               "ID ***",
		"admin@example.com":                "***@example.com",
		"https://example.com/hook?token=x": "https://example.com/***",
	} {
		if got := MaskMonitorReceiver(receiver); got != want {
			t.Errorf("MaskMonitorReceiver(%q) = %q, want %q", receiver, got, want)
		}
	}
}
