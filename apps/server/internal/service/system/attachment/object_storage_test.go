package attachment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"vogo/internal/library/objectstore"
)

// 对象存储的请求只能走受出站地址策略保护的客户端（SDK 客户端只在 OpenObjectStoreWith 里建立，全仓扫描见
// internal/test/repocheck/object_storage_client_test.go）：存储地址指向本机等内网地址时请求被拦下，到不了那个地址。
func TestObjectStorageRequestsToPrivateAddressesAreBlocked(t *testing.T) {
	var reached atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer server.Close()
	ctx := context.Background()

	store, err := OpenObjectStoreWith(ctx, objectstore.Config{Driver: "s3", Endpoint: server.URL, Bucket: "attachments", Region: "us-east-1"},
		storageCredentials{AccessKey: "AK", SecretKey: "SK"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Head(ctx, "tenant-a/report.pdf"); err == nil {
		t.Fatal("a request to a loopback storage address must fail")
	}
	if count := reached.Load(); count != 0 {
		t.Fatalf("a request to a loopback storage address must be blocked before it is sent, the server got %d requests", count)
	}
}
