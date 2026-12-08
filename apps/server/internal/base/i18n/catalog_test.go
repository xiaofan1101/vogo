package i18n

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var hanPattern = regexp.MustCompile(`\p{Han}`)

// 翻译表：每个领域一个文件，编码以文件名开头；中英文编码相同、参数相同；英文里没有中文。
func TestCatalogFilesAreConsistent(t *testing.T) {
	files := map[Lang]map[string]map[string]string{}
	for _, lang := range Languages {
		files[lang] = map[string]map[string]string{}
		entries, err := fs.ReadDir(localeFiles, "locales/"+string(lang))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || path.Ext(entry.Name()) != ".json" {
				t.Fatalf("%s/%s: only .json files belong in a language directory", lang, entry.Name())
			}
			messages, err := readCatalogFile(string(lang), entry.Name())
			if err != nil {
				t.Fatal(err)
			}
			domain := strings.TrimSuffix(entry.Name(), ".json")
			for key, text := range messages {
				if !strings.HasPrefix(key, domain+".") {
					t.Errorf("%s/%s: key %s must start with %s.", lang, entry.Name(), key, domain)
				}
				if strings.TrimSpace(text) == "" {
					t.Errorf("%s/%s: key %s has empty text", lang, entry.Name(), key)
				}
				if lang == EnUS && hanPattern.MatchString(text) {
					t.Errorf("en-US/%s: key %s contains Chinese: %q", entry.Name(), key, text)
				}
			}
			files[lang][entry.Name()] = messages
		}
	}
	zh, en := files[ZhCN], files[EnUS]
	if !slices.Equal(sortedKeys(zh), sortedKeys(en)) {
		t.Fatalf("zh-CN files %v and en-US files %v differ", sortedKeys(zh), sortedKeys(en))
	}
	for name, zhMessages := range zh {
		enMessages := en[name]
		for key, zhText := range zhMessages {
			enText, ok := enMessages[key]
			if !ok {
				t.Errorf("%s: en-US is missing %s", name, key)
				continue
			}
			if !slices.Equal(placeholders(zhText), placeholders(enText)) {
				t.Errorf("%s: %s placeholders differ: zh %v en %v", name, key, placeholders(zhText), placeholders(enText))
			}
		}
		for key := range enMessages {
			if _, ok := zhMessages[key]; !ok {
				t.Errorf("%s: zh-CN is missing %s", name, key)
			}
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func placeholders(text string) []string {
	var names []string
	for _, match := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}
