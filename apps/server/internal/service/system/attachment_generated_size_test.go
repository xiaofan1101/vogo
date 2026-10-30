package system

import (
	"context"
	"errors"
	"testing"
)

// 系统生成的文件（例如导出）和迁移中的文件不受租户「上传大小上限」限制，否则租户调小上限后导出会失败。
func TestServerGeneratedFilesSkipTheUploadSizeLimit(t *testing.T) {
	for _, source := range []attachmentUploadSource{
		{size: 1 << 40, generatedByServer: true},
		{size: 1 << 40, relocating: true},
	} {
		if err := checkPlannedUploadSize(context.Background(), source); err != nil {
			t.Fatalf("source %+v must skip the upload size limit, got %v", source, err)
		}
	}
}

// S3、OSS 用单次 PUT 上传，单个对象最大 5 GB；超过时直接拒绝，迁移里按源文件问题跳过，不能无限重试。
func TestObjectStorageRejectsFilesBeyondASinglePut(t *testing.T) {
	source := attachmentUploadSource{name: "big.zip", size: maxSingleObjectPutBytes + 1, relocating: true}
	if _, err := planRemoteUploadObject(context.Background(), "default", 1, source, "s3"); !errors.Is(err, errObjectExceedsSinglePut) {
		t.Fatalf("an object beyond a single PUT must be rejected, got %v", err)
	}
	source.size = maxSingleObjectPutBytes
	if _, err := planRemoteUploadObject(context.Background(), "default", 1, source, "s3"); err != nil {
		t.Fatalf("an object at the single PUT limit must be accepted, got %v", err)
	}
}
