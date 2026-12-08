package i18n

import (
	"encoding/json"
	"regexp"
	"strings"
)

// 初始化 SQL 写入的内置数据（内置角色、部门、岗位、定时任务、字典等）的名称和说明存翻译编码，形如 <领域>.seed.<名称>。
// 接口返回、报错参数和导出文件里遇到这类编码时按语言换成译文；管理员改过的名称是数据，原样显示。

const seedSegment = ".seed."

var seedTokenPattern = regexp.MustCompile(`"([a-z][a-z0-9_]*\.seed\.[A-Za-z0-9_.-]+)"`)

// IsSeedKey 判断取值是否为登记过的内置数据编码。
func IsSeedKey(value string) bool {
	return strings.Contains(value, seedSegment) && Has(value)
}

// SeedText 把内置数据编码按指定语言换成译文，其余取值原样返回。
func SeedText(lang Lang, value string) string {
	if IsSeedKey(value) {
		return Text(lang, value, nil)
	}
	return value
}

// KeepSeedKey 返回编辑内置数据时要存的文字。编辑表单显示的是译文，原样提交回来（等于编码本身或它在任一语言下的译文）
// 说明没改，保留编码，之后照旧按查看人语言显示；改过的按提交的文字存，之后当数据原样显示。
func KeepSeedKey(stored, submitted string) string {
	if !IsSeedKey(stored) || submitted == stored {
		return submitted
	}
	for _, lang := range Languages {
		if submitted == Text(lang, stored, nil) {
			return stored
		}
	}
	return submitted
}

// SeedKeys 返回某个领域的内置数据编码，用作按译文搜索的候选编码。
func SeedKeys(domain string) []string {
	return KeysWithPrefix(domain + seedSegment)
}

// LocalizeSeedJSON 把 JSON 里值正好是内置数据编码的字符串换成指定语言的译文；没有这类编码时原样返回。
func LocalizeSeedJSON(lang Lang, raw []byte) []byte {
	if !strings.Contains(string(raw), seedSegment) {
		return raw
	}
	return seedTokenPattern.ReplaceAllFunc(raw, func(token []byte) []byte {
		key := string(token[1 : len(token)-1])
		if !Has(key) {
			return token
		}
		localized, err := json.Marshal(Text(lang, key, nil))
		if err != nil {
			return token
		}
		return localized
	})
}
