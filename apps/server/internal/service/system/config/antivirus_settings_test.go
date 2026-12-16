package config

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/antivirus"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 连不上 clamd 的提示按请求语言显示：失败原因也按编码翻译，系统报错原文原样带出，英文界面不出现中文。
func TestPingClamdFailureIsShownInTheRequestLanguage(t *testing.T) {
	address := closedAddress(t)
	err := pingClamd(languageContext(i18n.EnUS), antivirus.Config{Enabled: true, Address: address, Timeout: 2 * time.Second, MaxBytes: 1})

	reason, message, ok := inputerror.ClientText(languageContext(i18n.EnUS), err)
	want := "Could not connect to clamd (" + address + "), so nothing was saved. Make sure clamd is running on the server and the address is correct. Reason: Failed to connect to clamd: dial tcp " + address
	if !ok || reason != "config.clamd_unreachable" || !strings.HasPrefix(message, want) || regexp.MustCompile(`\p{Han}`).MatchString(message) {
		t.Fatalf("ClientText() = %q %q %v", reason, message, ok)
	}
	_, chinese, _ := inputerror.ClientText(languageContext(i18n.ZhCN), err)
	if !strings.Contains(chinese, "原因：连接 clamd 失败：dial tcp "+address) {
		t.Fatalf("中文提示 = %q", chinese)
	}
}

// languageContext 是带界面语言的请求上下文。
func languageContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}
