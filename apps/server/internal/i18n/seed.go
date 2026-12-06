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
