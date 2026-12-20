package i18n

import (
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"sync/atomic"

	"github.com/gogf/gf/v2/errors/gerror"
)

//go:embed locales
var localeFiles embed.FS

// catalog 是全部翻译表：语言 → 编码 → 文案。
type catalog map[Lang]map[string]string

var loaded atomic.Pointer[catalog]

func init() {
	c, err := loadCatalog()
	if err != nil {
		panic(err)
	}
	loaded.Store(&c)
}

func currentCatalog() catalog {
	return *loaded.Load()
}

func loadCatalog() (catalog, error) {
	c := catalog{}
	for _, lang := range Languages {
		c[lang] = map[string]string{}
		entries, err := fs.ReadDir(localeFiles, "locales/"+string(lang))
		if err != nil {
			return nil, gerror.Wrapf(err, "读取翻译表目录 %s 失败", lang)
		}
		for _, entry := range entries {
			if entry.IsDir() || path.Ext(entry.Name()) != ".json" {
				continue
			}
			messages, err := readCatalogFile(string(lang), entry.Name())
			if err != nil {
				return nil, err
			}
			for key, text := range messages {
				if _, exists := c[lang][key]; exists {
					return nil, gerror.Newf("翻译表 %s 的编码 %s 重复登记", lang, key)
				}
				c[lang][key] = text
			}
		}
	}
	return c, nil
}

func readCatalogFile(lang, name string) (map[string]string, error) {
	raw, err := localeFiles.ReadFile("locales/" + lang + "/" + name)
	if err != nil {
		return nil, gerror.Wrapf(err, "读取翻译表 %s/%s 失败", lang, name)
	}
	var messages map[string]string
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, gerror.Wrapf(err, "翻译表 %s/%s 不是「编码 → 文案」的 JSON 对象", lang, name)
	}
	return messages, nil
}
