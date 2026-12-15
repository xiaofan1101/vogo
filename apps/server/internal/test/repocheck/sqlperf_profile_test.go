package repocheck

import (
	"os"
	"regexp"
	"sort"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"gopkg.in/yaml.v3"
)

var initTablePattern = regexp.MustCompile(`(?m)^CREATE TABLE (?:IF NOT EXISTS )?(?:shared|public)\.([a-z_0-9]+)`)

// SQL 大数据量性能测试按 profile.yaml 给每张表定行数；新加的表没登记就测不到它，删掉的表要一起删。
func TestEveryInitTableIsRegisteredInSQLPerfProfile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string]bool{}
		for _, path := range []string{"../../../manifest/sql/public.sql", "../../../manifest/sql/shared.sql"} {
			for _, m := range initTablePattern.FindAllStringSubmatch(readInitSQL(t, path), -1) {
				tables[m[1]] = true
			}
		}
		raw, err := os.ReadFile("../../../hack/tools/sqlperf/profile.yaml")
		t.AssertNil(err)
		var profile struct {
			Tables map[string]struct {
				Class string `yaml:"class"`
			} `yaml:"tables"`
		}
		t.AssertNil(yaml.Unmarshal(raw, &profile))
		var missing, stale []string
		for name := range tables {
			if _, ok := profile.Tables[name]; !ok {
				missing = append(missing, name)
			}
		}
		for name := range profile.Tables {
			if !tables[name] {
				stale = append(stale, name)
			}
		}
		sort.Strings(missing)
		sort.Strings(stale)
		if len(missing) > 0 || len(stale) > 0 {
			t.Errorf("hack/tools/sqlperf/profile.yaml 和初始化 SQL 的表对不上：没登记 %v，已不存在 %v", missing, stale)
		}
	})
}
