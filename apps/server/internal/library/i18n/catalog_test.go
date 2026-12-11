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

// 不该出现汉字的语言：除繁中、日文（本身用汉字）以外的语言。
var languagesWithoutHan = []Lang{EnUS, KoKR, FrFR, DeDE, EsES, PtBR, RuRU, ItIT, ViVN, ThTH, IdID, TrTR, ArEG}

// 翻译表：每个领域一个文件，编码以文件名开头；每种语言的文件、编码、参数都和 zh-CN 相同；拼音文字和韩文里没有汉字。
func TestCatalogFilesAreConsistent(t *testing.T) {
	files := map[Lang]map[string]map[string]string{}
	for _, lang := range Languages {
		files[lang] = readLanguageFiles(t, lang)
	}
	zh := files[ZhCN]
	for _, lang := range Languages {
		if lang != ZhCN {
			compareWithChinese(t, lang, zh, files[lang])
		}
	}
}

func readLanguageFiles(t *testing.T, lang Lang) map[string]map[string]string {
	t.Helper()
	entries, err := fs.ReadDir(localeFiles, "locales/"+string(lang))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]map[string]string{}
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
			if slices.Contains(languagesWithoutHan, lang) && hanPattern.MatchString(text) {
				t.Errorf("%s/%s: key %s contains Chinese: %q", lang, entry.Name(), key, text)
			}
		}
		files[entry.Name()] = messages
	}
	return files
}

func compareWithChinese(t *testing.T, lang Lang, zh, other map[string]map[string]string) {
	t.Helper()
	if !slices.Equal(sortedKeys(zh), sortedKeys(other)) {
		t.Errorf("zh-CN files %v and %s files %v differ", sortedKeys(zh), lang, sortedKeys(other))
		return
	}
	for name, zhMessages := range zh {
		messages := other[name]
		for key, zhText := range zhMessages {
			text, ok := messages[key]
			if !ok {
				t.Errorf("%s: %s is missing %s", name, lang, key)
				continue
			}
			if !slices.Equal(placeholders(zhText), placeholders(text)) {
				t.Errorf("%s: %s placeholders differ: zh %v %s %v", name, key, placeholders(zhText), lang, placeholders(text))
			}
		}
		for key := range messages {
			if _, ok := zhMessages[key]; !ok {
				t.Errorf("%s: zh-CN is missing %s (found in %s)", name, key, lang)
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
