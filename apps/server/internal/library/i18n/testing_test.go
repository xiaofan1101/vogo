package i18n

import "testing"

// useCatalog 在测试里换一份翻译表，返回恢复原表的函数。
func useCatalog(t *testing.T, c catalog) func() {
	t.Helper()
	previous := loaded.Load()
	loaded.Store(&c)
	return func() { loaded.Store(previous) }
}
