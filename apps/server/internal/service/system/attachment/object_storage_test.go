package attachment

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

// 对象存储的请求只能走受出站地址策略保护的客户端：SDK 客户端只在 OpenObjectStoreWith 里建立，取的是
// ObjectStorageHTTPClient，它默认就是附件统一的出站客户端（只有测试会替换）。
func TestObjectStorageRequestsUseTheSSRFSafeClient(t *testing.T) {
	if source := sourcecheck.Read(t, "object_storage.go"); !strings.Contains(source, "var ObjectStorageHTTPClient = AttachmentOutboundHTTPClient") {
		t.Fatal("object storage requests must default to the SSRF-safe outbound client")
	}
	// 扫描整个 service/system（附件、存储配置等各子包），不只本目录。
	opened := map[string]int{}
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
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
	if len(opened) != 1 || opened["../attachment/object_storage.go"] != 1 {
		t.Fatalf("object storage clients must only be opened by OpenObjectStoreWith, got %v", opened)
	}
}
