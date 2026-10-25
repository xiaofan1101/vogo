package config

import "testing"

func TestIsPlatformConfigKey(t *testing.T) {
	for _, key := range []string{
		"system.timezone", "sys.log.module", "upload.driver", "upload.localPath",
		"upload.s3.endpoint", "upload.s3.accessKey", "upload.minio.bucket", "upload.oss.secretKey",
	} {
		if !IsPlatformConfigKey(key) {
			t.Fatalf("%s must be maintained by the platform only", key)
		}
	}
	for _, key := range []string{"site.name", "upload.maxSizeMb", "upload.allowedExt", "upload.signUrlExpireSeconds", "auth.accessTokenExpireMinutes", "upload.s3"} {
		if IsPlatformConfigKey(key) {
			t.Fatalf("%s must stay tenant configurable", key)
		}
	}
}
