package config

import "testing"

// 后台访问地址会拼进发到站外的链接：只收 https 的来源（本机可以用 http），不能带路径、参数、账号；留空表示没有。
func TestAdminOriginAcceptsOnlyAnOrigin(t *testing.T) {
	for value, want := range map[string]string{
		"": "", "  ": "",
		"https://Admin.Example.com/": "https://admin.example.com", "https://admin.example.com:8443": "https://admin.example.com:8443",
		"http://localhost:8888": "http://localhost:8888",
	} {
		if got, err := adminOriginFromValue(value); err != nil || got != want {
			t.Errorf("%q = %q %v, want %q", value, got, err, want)
		}
	}
	for _, value := range []string{"http://admin.example.com", "admin.example.com", "https://admin.example.com/admin", "https://admin.example.com?x=1", "https://user@admin.example.com", "javascript:alert(1)", `https://a.example.com"><b>`} {
		if got, err := adminOriginFromValue(value); err == nil {
			t.Errorf("%q was accepted as %q", value, got)
		}
	}
}
