package repocheck

import (
	"os"
	"path/filepath"
	"testing"
)

// GoFrame 自带的 i18n 会自动加载下面这几个目录（相对 apps/server），参数校验器又会把每条自定义报错交给它翻译：
// 目录里一旦放了翻译文件，校验报错的编码就会被换成固定语言的文字，不再按请求语言翻译。本项目的文案只放 locales/。
func TestFrameworkI18nFoldersStayAbsent(t *testing.T) {
	for _, dir := range []string{"manifest/i18n", "manifest/config/i18n", "i18n"} {
		_, err := os.Stat(filepath.Join("..", "..", "..", dir))
		if err == nil {
			t.Errorf("%s 不能存在：GoFrame 会自动加载它，校验报错的编码会被换成固定语言的文字；文案放 internal/library/i18n/locales", dir)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
