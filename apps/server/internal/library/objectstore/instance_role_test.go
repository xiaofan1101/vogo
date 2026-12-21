package objectstore

import (
	"context"
	"testing"
	"time"

	"github.com/minio/minio-go/v7/pkg/credentials"
)

// 没填访问密钥时只用云服务器实例角色：环境变量里的 AWS 密钥和元数据地址都不认（Server 不读环境变量）。
// 本机没有实例元数据服务，取凭据应当失败，而不是拿到环境变量里的密钥。
func TestMissingKeysUseOnlyTheInstanceRole(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAFROMENVIRONMENT")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-from-environment")
	t.Setenv("MINIO_ACCESS_KEY", "minio-from-environment")
	t.Setenv("MINIO_SECRET_KEY", "minio-secret-from-environment")
	t.Setenv("AWS_EC2_METADATA_SERVICE_ENDPOINT", "http://127.0.0.1:1")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if value, err := instanceRoleCredentials().Retrieve(ctx); err == nil || value.AccessKeyID == "AKIAFROMENVIRONMENT" {
		t.Fatalf("S3 credentials = %q, %v; want the instance role only", value.AccessKeyID, err)
	}
	value, err := minioDefaultCredentials().GetWithContext(&credentials.CredContext{Context: ctx})
	if err == nil || value.AccessKeyID == "AKIAFROMENVIRONMENT" || value.AccessKeyID == "minio-from-environment" {
		t.Fatalf("MinIO credentials = %q, %v; want the instance role only", value.AccessKeyID, err)
	}
}
