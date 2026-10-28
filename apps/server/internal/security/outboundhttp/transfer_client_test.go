package outboundhttp

import (
	"net/http"
	"testing"
	"time"
)

// 传输大对象时，响应头仍按短超时返回，但整个传输按传输超时计算，不会被响应头超时截断。
func TestTransferClientSeparatesHeaderAndTransferTimeouts(t *testing.T) {
	policy, err := NewPolicy(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := NewTransferClient(policy, 30*time.Second, 6*time.Hour)
	if client.Timeout != 6*time.Hour {
		t.Fatalf("transfer timeout = %s, want 6h", client.Timeout)
	}
	transport := client.Transport.(safeRoundTripper).next.(*http.Transport)
	if transport.ResponseHeaderTimeout != 30*time.Second {
		t.Fatalf("response header timeout = %s, want 30s", transport.ResponseHeaderTimeout)
	}
	if fallback := NewTransferClient(policy, 30*time.Second, time.Second); fallback.Timeout != 30*time.Second {
		t.Fatalf("a transfer timeout shorter than the header timeout must be raised, got %s", fallback.Timeout)
	}
}
