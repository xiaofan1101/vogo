package service

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSharedInitSQLBusinessTablesKeepSuitableCommonFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string][]string{
			"shared.cms_article": {"remark"},
			"shared.cms_block":   {"remark"},
			"shared.cms_page":    {"sort", "remark"},
			"shared.sys_app":     {"sort"},
			"shared.tenant_member": {
				"register_at",
				"register_ip",
			},
		}

		for table, fields := range tables {
			columns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", table)
			for _, field := range fields {
				t.Assert(columns[field], true)
			}
		}
	})
}

func initSQLTableColumns(t *gtest.T, path string, table string) map[string]bool {
	content, err := os.ReadFile(path)
	t.AssertNil(err)

	pattern := regexp.MustCompile(`(?s)CREATE TABLE ` + regexp.QuoteMeta(table) + ` \((.*?)\n\);`)
	matches := pattern.FindStringSubmatch(string(content))
	t.Assert(len(matches), 2)

	columns := map[string]bool{}
	for _, line := range strings.Split(matches[1], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "CONSTRAINT ") {
			continue
		}
		name := strings.Trim(strings.Fields(line)[0], `"`)
		columns[name] = true
	}
	return columns
}
