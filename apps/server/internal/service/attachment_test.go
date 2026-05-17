package service

import (
	"os"
	"path/filepath"
	"testing"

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

func TestObjectStoragePublicURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(objectStoragePublicURL("https://cdn.example.com/files/", "tenant/a.txt"), "https://cdn.example.com/files/tenant/a.txt")
		t.Assert(objectStoragePublicURL("", "tenant/a.txt"), "tenant/a.txt")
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
