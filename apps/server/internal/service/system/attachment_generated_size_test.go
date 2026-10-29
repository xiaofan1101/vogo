package system

import (
	"context"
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
