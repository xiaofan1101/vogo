package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// multiColumnOrder 是一次给 OrderDesc/OrderAsc 传了好几列的写法。
var multiColumnOrder = regexp.MustCompile(`Order(Desc|Asc)\("[^"]*,[^"]*"\)`)

// GoFrame 的 OrderDesc("a,b") 拼出来是 ORDER BY a,b DESC：只有最后一列倒序，前面的列照旧正序。流程中心的实例列表、
// 定义列表、任务和事件都这样写过，列表把最早的排在最前，也用不上按时间倒序的索引。多列要分开写：
// OrderDesc("a").OrderDesc("b")，或者 Order("a DESC, b DESC")。
func TestOrderDescAndOrderAscTakeOneColumn(t *testing.T) {
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for number, line := range strings.Split(string(source), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			if match := multiColumnOrder.FindString(line); match != "" {
				t.Errorf("%s:%d：%s 只给最后一列排序，多列要分开写", path, number+1, match)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
