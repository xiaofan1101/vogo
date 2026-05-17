package service

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSanitizeUploadFilename(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(sanitizeUploadFilename("../../secret.txt"), "secret.txt")
		t.Assert(sanitizeUploadFilename(""), "file")
	})
}

func TestValidateUploadSize(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateUploadSize(1024, 1))
		t.AssertNil(validateUploadSize(0, 1))
		t.AssertNE(validateUploadSize(2*1024*1024, 1), nil)
		t.AssertNil(validateUploadSize(2*1024*1024, 0))
	})
}

func TestValidateUploadExtension(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateUploadExtension("report.pdf", []string{".pdf", ".png"}))
		t.AssertNil(validateUploadExtension("avatar.PNG", []string{".png"}))
		t.AssertNE(validateUploadExtension("shell.exe", []string{".pdf", ".png"}), nil)
		t.AssertNil(validateUploadExtension("shell.exe", nil))
	})
}

func TestScanUploadContentBytes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(scanUploadContentBytes([]byte("plain invoice file")))
		t.AssertNE(scanUploadContentBytes([]byte(eicarTestSignature)), nil)
	})
}

func TestBuildUploadScanCommand(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		name, args, err := buildUploadScanCommand("clamscan --no-summary", "/tmp/upload.bin")
		t.AssertNil(err)
		t.Assert(name, "clamscan")
		t.Assert(args, []string{"--no-summary", "/tmp/upload.bin"})

		_, _, err = buildUploadScanCommand("", "/tmp/upload.bin")
		t.AssertNE(err, nil)
	})
}

func TestObjectStoragePublicURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(objectStoragePublicURL("https://cdn.example.com/files/", "tenant/a.txt"), "https://cdn.example.com/files/tenant/a.txt")
		t.Assert(objectStoragePublicURL("", "tenant/a.txt"), "tenant/a.txt")
	})
}

func TestBuildS3PresignedGetURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		rawURL, err := buildS3PresignedGetURL(
			"https://s3.example.com",
			"bucket",
			"tenant-a/invoice 1.pdf",
			"us-east-1",
			"AK",
			"SK",
			600,
			now,
		)
		t.AssertNil(err)

		parsed, err := url.Parse(rawURL)
		t.AssertNil(err)
		t.Assert(parsed.Scheme, "https")
		t.Assert(parsed.Host, "s3.example.com")
		t.Assert(parsed.EscapedPath(), "/bucket/tenant-a/invoice%201.pdf")
		t.Assert(parsed.Query().Get("X-Amz-Algorithm"), "AWS4-HMAC-SHA256")
		t.Assert(parsed.Query().Get("X-Amz-Expires"), "600")
		t.AssertNE(parsed.Query().Get("X-Amz-Signature"), "")
	})
}

func TestBuildOssPresignedGetURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		rawURL, err := buildOssPresignedGetURL(
			"https://oss-cn.example.com",
			"bucket",
			"tenant-a/invoice 1.pdf",
			"AK",
			"SK",
			600,
			now,
		)
		t.AssertNil(err)

		parsed, err := url.Parse(rawURL)
		t.AssertNil(err)
		t.Assert(parsed.Scheme, "https")
		t.Assert(parsed.Host, "oss-cn.example.com")
		t.Assert(parsed.EscapedPath(), "/bucket/tenant-a/invoice%201.pdf")
		t.Assert(parsed.Query().Get("OSSAccessKeyId"), "AK")
		t.Assert(parsed.Query().Get("Expires"), "1779012600")
		t.AssertNE(parsed.Query().Get("Signature"), "")
	})
}

func TestDeleteLocalAttachmentObjectIgnoresMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "delete-me.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("write temp file failed: %v", err)
	}
	if err := deleteAttachmentObject(t.Context(), "local", path, ""); err != nil {
		t.Fatalf("delete local object failed: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat error: %v", err)
	}
	if err := deleteAttachmentObject(t.Context(), "local", path, ""); err != nil {
		t.Fatalf("delete missing local object should be idempotent: %v", err)
	}
}
