package system

import (
	"net/http"
	"testing"
	"time"
)

// S3 签名时间必须是 UTC；系统时区不是 UTC 时，传入本地时间也要按 UTC 签名。
func TestS3SignatureUsesUTCForLocalTimes(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 10, 28, 9, 30, 0, 0, shanghai)
	req, err := http.NewRequest(http.MethodHead, "https://s3.example.com/bucket/key", nil)
	if err != nil {
		t.Fatal(err)
	}
	SignS3RequestWithToken(req, nil, "us-east-1", "access", "secret", "", now)
	if got := req.Header.Get("X-Amz-Date"); got != "20261028T013000Z" {
		t.Fatalf("X-Amz-Date = %s, want UTC 20261028T013000Z", got)
	}
}
