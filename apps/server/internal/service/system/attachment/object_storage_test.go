package attachment

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

// 对象存储的请求只能走受出站地址策略保护的客户端：SDK 客户端只在 OpenObjectStoreWith 里建立（全仓扫描见
// internal/test/repocheck/object_storage_client_test.go），取的是 ObjectStorageHTTPClient，它默认就是附件统一的出站客户端（只有测试会替换）。
func TestObjectStorageRequestsUseTheSSRFSafeClient(t *testing.T) {
	if source := sourcecheck.Read(t, "object_storage.go"); !strings.Contains(source, "var ObjectStorageHTTPClient = AttachmentOutboundHTTPClient") {
		t.Fatal("object storage requests must default to the SSRF-safe outbound client")
	}
}
