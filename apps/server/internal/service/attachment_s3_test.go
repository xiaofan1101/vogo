package service

import (
	"strings"
	"testing"
	"time"
)

func TestBuildS3PresignedGetURLWithTokenIncludesSecurityToken(t *testing.T) {
	url, err := buildS3PresignedGetURLWithToken(
		"https://s3.example.com",
		"bucket-a",
		"tenant/default/a.txt",
		"us-east-1",
		"access-key",
		"secret-key",
		"session-token",
		300,
		time.Unix(1_700_000_000, 0),
	)
	if err != nil {
		t.Fatalf("build presigned url failed: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Security-Token=session-token") {
		t.Fatalf("presigned url should include session token, got: %s", url)
	}
}
