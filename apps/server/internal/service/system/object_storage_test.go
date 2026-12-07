package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

// 对象存储的请求只能走受出站地址策略保护的客户端：SDK 客户端只在 openObjectStoreWith 里建立，取的是
// ObjectStorageHTTPClient，它默认就是附件统一的出站客户端（只有测试会替换）。
func TestObjectStorageRequestsUseTheSSRFSafeClient(t *testing.T) {
	if source := sourcecheck.Read(t, "object_storage.go"); !strings.Contains(source, "var ObjectStorageHTTPClient = AttachmentOutboundHTTPClient") {
		t.Fatal("object storage requests must default to the SSRF-safe outbound client")
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	opened := map[string]int{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if count := strings.Count(string(source), "objectstore.Open("); count > 0 {
			opened[file] = count
		}
	}
	if len(opened) != 1 || opened["object_storage.go"] != 1 {
		t.Fatalf("object storage clients must only be opened by openObjectStoreWith, got %v", opened)
	}
}
