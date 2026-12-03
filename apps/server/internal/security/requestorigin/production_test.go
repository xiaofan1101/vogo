package requestorigin

import (
	"strings"
	"testing"
)

// 生产环境的跨域白名单不能留开发地址：本机来源的页面（本地开发服务器、本机任意程序起的网页）可以带着用户 Cookie 调生产接口。
func TestProductionRejectsLoopbackOrigins(t *testing.T) {
	for _, origin := range []string{
		"http://localhost:5666",
		"https://LOCALHOST",
		"http://admin.localhost:5666",
		"http://127.0.0.1:5666",
		"http://127.0.0.2",
		"http://[::1]:5666",
	} {
		err := ValidateOriginsForMode("product", []string{"https://admin.example.com", origin})
		if err == nil || !strings.Contains(err.Error(), "server.cors.allowedOrigins") {
			t.Errorf("product mode must reject %s with a message naming the config key, got %v", origin, err)
		}
	}
}

func TestProductionAcceptsPublicOriginsAndDevelopmentAcceptsLoopback(t *testing.T) {
	if err := ValidateOriginsForMode("production", []string{"https://admin.example.com", "https://www.example.com"}); err != nil {
		t.Fatalf("public origins must be accepted: %v", err)
	}
	if err := ValidateOriginsForMode("product", nil); err != nil {
		t.Fatalf("an empty allowlist (same-origin only) must be accepted: %v", err)
	}
	if err := ValidateOriginsForMode("develop", []string{"http://localhost:5666", "http://127.0.0.1:5666"}); err != nil {
		t.Fatalf("development mode must accept loopback origins: %v", err)
	}
}
