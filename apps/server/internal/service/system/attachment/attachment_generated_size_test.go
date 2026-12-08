package attachment

import (
	"context"
	"testing"

	"vogo/internal/base/inputerror"
	"vogo/internal/testutil/pgtest"
)

// 系统生成的文件（例如导出）和迁移中的文件不受租户「上传大小上限」限制，否则租户调小上限后导出会失败。
func TestServerGeneratedFilesSkipTheUploadSizeLimit(t *testing.T) {
	for _, source := range []AttachmentUploadSource{
		{Size: 1 << 40, GeneratedByServer: true},
		{Size: 1 << 40, Relocating: true},
	} {
		if err := checkPlannedUploadSize(context.Background(), source); err != nil {
			t.Fatalf("source %+v must skip the upload size limit, got %v", source, err)
		}
	}
}

// 对象存储用一次 PUT 写入的对象有上限：UCloud US3 1 GB，其余 5 GB；超过时直接拒绝并写明上限，
// 迁移里按源文件问题跳过，不能无限重试。
func TestObjectStorageRejectsFilesBeyondASinglePut(t *testing.T) {
	for driver, limit := range map[string]int64{"s3": 5 << 30, "minio": 5 << 30, "oss": 5 << 30, "cos": 5 << 30, "us3": 1 << 30} {
		source := AttachmentUploadSource{Name: "big.zip", Size: limit + 1, Relocating: true}
		_, err := planRemoteUploadObject(context.Background(), "default", 1, source, driver)
		message, ok := inputerror.Message(err)
		if !IsObjectExceedsSinglePut(err) || !ok || message.Params["max"] != limit>>30 {
			t.Fatalf("%s: an object beyond a single PUT must be rejected with the limit, got %v (%+v)", driver, err, message)
		}
	}
}

// 正好到上限的对象可以一次 PUT；分片上传由存储拼接，不受一次 PUT 的上限限制（规划对象位置要读租户，所以连库）。
func TestObjectStorageAcceptsFilesAtTheSinglePutLimitPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	for _, test := range []struct {
		driver string
		source AttachmentUploadSource
	}{
		{"s3", AttachmentUploadSource{Name: "big.zip", Size: 5 << 30, Relocating: true}},
		{"us3", AttachmentUploadSource{Name: "big.zip", Size: 1 << 30, Relocating: true}},
		{"us3", AttachmentUploadSource{Name: "big.zip", Size: 5 << 30, Relocating: true, multipart: true}},
	} {
		if _, err := planRemoteUploadObject(context.Background(), "default", 1, test.source, test.driver); err != nil {
			t.Fatalf("%s %+v must be accepted, got %v", test.driver, test.source, err)
		}
	}
}
