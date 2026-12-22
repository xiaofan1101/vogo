package middleware

import "testing"

// 代码生成会在服务器上改写源码、执行 gf gen dao 并建表，只在开发模式可用，测试和生产模式一律拒绝。
func TestDevToolsAreAvailableOnlyInDevelopMode(t *testing.T) {
	for mode, want := range map[string]bool{
		"product":    false,
		"production": false,
		"testing":    false,
		"develop":    true,
		" Develop ":  true,
	} {
		if got := canUseDevTools(mode); got != want {
			t.Errorf("canUseDevTools(%q) = %v, want %v", mode, got, want)
		}
	}
}
