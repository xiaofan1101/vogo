package main

import (
	"regexp"
	"strconv"
	"strings"

	"vogo/internal/library/pgmodel"
	"vogo/internal/test/sqlrecord"
)

// pgmodel.LargePage 按总数选写法：不超过 pgmodel.ListTotalCap 时先取全部命中行再排序，更多时直接按顺序翻。回放时换了关键字，
// 命中行数和当初选写法时不一样，两种写法都会被拿去跑它用不到的数据量。

const matchedKeysMark = "OFFSET 0) AS matched"

var directPageRe = regexp.MustCompile(`(?i)\bIN\s*\(\(SELECT\b.*\bLIMIT\s+(\d+)\s+OFFSET\s+0\)`)

func isMatchedKeys(statement string) bool {
	return strings.Contains(statement, matchedKeysMark)
}

// largePageCallers 是用 pgmodel.LargePage 取页的函数：采集到过「先取全部命中行」的写法。函数名和 checkResult.Caller 写法一致。
func largePageCallers(shapes []*sqlrecord.Shape) map[string]bool {
	callers := map[string]bool{}
	for _, s := range shapes {
		if isMatchedKeys(s.SQL) {
			callers[topName(s.Callers)] = true
		}
	}
	return callers
}

// unusedLargePageForm 按执行计划里的实际行数判断：代码在这种命中行数下不会用这种写法时返回原因，否则返回空。
func unusedLargePageForm(statement, variant string, largePage bool, plan map[string]any) string {
	if isMatchedKeys(statement) {
		matched := 0.0
		walkPlan(plan, func(node map[string]any, loops float64) {
			if alias, _ := node["Alias"].(string); alias == "matched" {
				matched = max(matched, number(node["Actual Rows"])*loops)
			}
		})
		if matched > pgmodel.ListTotalCap {
			return "命中超过总数上限，代码不会先取全部命中行"
		}
		return ""
	}
	page := directPageRe.FindStringSubmatch(statement)
	if !largePage || variant == "deep-page" || page == nil {
		return ""
	}
	if size, err := strconv.ParseFloat(page[1], 64); err == nil && number(plan["Actual Rows"]) < size {
		return "命中不够一页，代码会先取全部命中行，不会直接按顺序翻"
	}
	return ""
}
