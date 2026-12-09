package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 全部 service 的数据库写入都不能丢弃错误，否则请求事务无法回滚。
func TestRoleAndUserRelationshipMutationsDoNotDiscardDatabaseErrors(t *testing.T) {
	err := filepath.WalkDir(filepath.Join("..", "..", "service"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(source), "_, _ = dao.") {
			t.Errorf("%s must propagate relationship mutation errors so the request transaction can roll back", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
