package requestorigin

import (
	"context"
	"testing"
)

func TestIsTrustedOriginRequiresExactOriginOrSameOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		host    string
		scheme  string
		allowed []string
		want    bool
	}{
		{name: "same origin", origin: "https://console.example.com", host: "console.example.com", scheme: "https", want: true},
		{name: "configured development origin", origin: "http://localhost:5666", host: "localhost:8888", scheme: "http", allowed: []string{"http://localhost:5666"}, want: true},
		{name: "host suffix attack", origin: "https://console.example.com.evil.test", host: "console.example.com", scheme: "https", allowed: []string{"https://console.example.com"}, want: false},
		{name: "scheme mismatch", origin: "http://console.example.com", host: "console.example.com", scheme: "https", want: false},
		{name: "port mismatch", origin: "https://console.example.com:444", host: "console.example.com", scheme: "https", want: false},
		{name: "wildcard configuration is not trusted", origin: "https://evil.test", host: "api.example.com", scheme: "https", allowed: []string{"*"}, want: false},
		{name: "origin with path is invalid", origin: "https://console.example.com/path", host: "api.example.com", scheme: "https", allowed: []string{"https://console.example.com/path"}, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsTrustedOrigin(test.origin, test.host, test.scheme, test.allowed); got != test.want {
				t.Fatalf("IsTrustedOrigin() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestIsValidBrowserOriginRejectsMissingAndOpaqueOrigins(t *testing.T) {
	for _, origin := range []string{"", "null", "file://", "https://example.com\r\nX-Fake: value"} {
		if IsTrustedOrigin(origin, "example.com", "https", nil) {
			t.Fatalf("untrusted browser origin %q was accepted", origin)
		}
	}
}

// 只和部署配置的 Origin 精确比对（规范化默认端口与大小写），没有“与请求同源”这条分支。
func TestIsConfiguredOriginMatchesOnlyDeploymentOrigins(t *testing.T) {
	t.Setenv(allowedOriginsEnvName, "https://Console.Example.com:443,http://localhost:5666")
	ctx := context.Background()
	for origin, want := range map[string]bool{
		"https://console.example.com":     true,
		"http://localhost:5666":           true,
		"https://console.example.com:444": false,
		"http://console.example.com":      false,
		"https://evil.example":            false,
		"":                                false,
	} {
		if got := IsConfiguredOrigin(ctx, origin); got != want {
			t.Fatalf("IsConfiguredOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
}
