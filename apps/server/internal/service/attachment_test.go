package service

import (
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
