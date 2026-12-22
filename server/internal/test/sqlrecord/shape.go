// Package sqlrecord 是 SQL 大数据量性能测试的采集格式：连库测试打开记录钩子后，把代码发出的每条 SQL
// 按「语句形状」去重写成 JSON 文件，hack/tools/sqlperf 读这些文件到大库上逐条执行。
package sqlrecord

import (
	"regexp"
	"strings"
)

// Arg 是一个参数值：Kind 是 null、str、int、float、bool、time、bytes、other 之一，Value 是它的文字形式。
type Arg struct {
	Kind  string `json:"k"`
	Value string `json:"v"`
}

// Shape 是一种语句形状：参数个数不同的 IN 列表和批量 VALUES、不同的 LIMIT/OFFSET 数值算同一种。
type Shape struct {
	Key string `json:"key"`
	// SQL 是第一次见到的原文，参数是 $n 占位符。
	SQL string `json:"sql"`
	// Samples 是前几次执行的参数，和 SQL 原文的占位符一一对应只对第一份成立；其余的占位符个数可能不同。
	Samples [][]Arg `json:"samples"`
	// Callers 是发出它的业务函数（调用栈里最内层的 vogo/internal 函数，不含测试文件）和次数。
	Callers map[string]int `json:"callers,omitempty"`
	// Entries 是调用栈里最外层的 vogo/internal 业务函数，大致对应一个功能的入口。
	Entries map[string]int `json:"entries,omitempty"`
	// Tests 是走到它的测试，最多记 maxTests 个。
	Tests map[string]int `json:"tests,omitempty"`
	// FixtureCount 是只由测试文件自己发出的次数（夹具），AppCount 是由业务代码发出的次数。
	FixtureCount int `json:"fixtureCount"`
	AppCount     int `json:"appCount"`
}

const (
	maxSamples = 3
	maxTests   = 5
)

var (
	whitespace      = regexp.MustCompile(`\s+`)
	placeholderList = regexp.MustCompile(`\$\d+(\s*,\s*\$\d+)+`)
	singleTupleList = regexp.MustCompile(`\(\$\d+\)(\s*,\s*\(\$\d+\))+`)
	tupleList       = regexp.MustCompile(`(\(\$\))(\s*,\s*\(\$\))+`)
	numberList      = regexp.MustCompile(`(?i)\bIN\s*\(\s*-?\d+(\s*,\s*-?\d+)*\s*\)`)
	limitNumber     = regexp.MustCompile(`(?i)\b(LIMIT|OFFSET)\s+\d+`)
	// tenantSearchPath 只认租户事务设 search_path 的那一句里的租户 schema 名（业务代码只在这里出现它）。不按 tenant_ 前缀
	// 全文替换：很多表名也以 tenant_ 开头（tenant_member、tenant_order），会被误当成 schema 名。
	tenantSearchPath  = regexp.MustCompile(`(?i)(\bsearch_path\s+TO\s+)"tenant_[a-z0-9_]{1,32}"`)
	singlePlaceholder = regexp.MustCompile(`\$\d+`)
)

// Normalize 把一条 SQL 归成形状：去掉多余空白，IN 列表、批量 VALUES、LIMIT/OFFSET 数值、search_path 里的租户 schema 名归一。
func Normalize(sql string) string {
	s := strings.TrimSpace(whitespace.ReplaceAllString(sql, " "))
	s = placeholderList.ReplaceAllString(s, "$$")
	s = singleTupleList.ReplaceAllString(s, "($$)")
	s = numberList.ReplaceAllString(s, "IN (#)")
	s = limitNumber.ReplaceAllString(s, "$1 #")
	s = tenantSearchPath.ReplaceAllString(s, `${1}"tenant_#"`)
	s = singlePlaceholder.ReplaceAllString(s, "$$")
	return tupleList.ReplaceAllString(s, "$1")
}

// Merge 把 other 并进 s（同一个 Key）。
func (s *Shape) Merge(other *Shape) {
	for _, sample := range other.Samples {
		if len(s.Samples) >= maxSamples {
			break
		}
		s.Samples = append(s.Samples, sample)
	}
	s.Callers = mergeCounts(s.Callers, other.Callers, 0)
	s.Entries = mergeCounts(s.Entries, other.Entries, 0)
	s.Tests = mergeCounts(s.Tests, other.Tests, maxTests)
	s.FixtureCount += other.FixtureCount
	s.AppCount += other.AppCount
}

func mergeCounts(into, from map[string]int, limit int) map[string]int {
	if len(from) == 0 {
		return into
	}
	if into == nil {
		into = make(map[string]int, len(from))
	}
	for name, count := range from {
		if _, ok := into[name]; !ok && limit > 0 && len(into) >= limit {
			continue
		}
		into[name] += count
	}
	return into
}
