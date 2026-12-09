package repocheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 对象存储的 SDK 客户端只能在 attachment 的 OpenObjectStoreWith 里建立，那里取的是防 SSRF 的出站客户端
// （见 service/system/attachment/object_storage_test.go）。扫描整个 internal/，任何包直接调用 objectstore.Open 都会绕过出站地址策略。
func TestObjectStoreClientsAreOpenedOnlyByOpenObjectStoreWith(t *testing.T) {
	opened := map[string]int{}
	err := filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if count := strings.Count(string(source), "objectstore.Open("); count > 0 {
			opened[filepath.ToSlash(path)] = count
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened["../../service/system/attachment/object_storage.go"] != 1 {
		t.Fatalf("object storage clients must only be opened by OpenObjectStoreWith, got %v", opened)
	}
}
