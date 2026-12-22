package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 关键字搜索一律不区分大小写（ILIKE）。GoFrame 的 WhereLike 生成区分大小写的 LIKE，只给固定前缀这类内部匹配用。
func TestKeywordSearchIgnoresCase(t *testing.T) {
	caseSensitive := regexp.MustCompile(`Like\([^\n]*pgmodel\.LikeContains\(`)
	serviceDir := currentTestDir(t)
	err := filepath.WalkDir(serviceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for number, line := range strings.Split(string(source), "\n") {
			if caseSensitive.MatchString(line) {
				t.Errorf("%s:%d: keyword search must ignore case, use Where(\"<column> ILIKE ?\", pgmodel.LikeContains(keyword))", relativeServicePath(serviceDir, path), number+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
