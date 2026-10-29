package config

import "testing"

func TestIsPlatformConfigKey(t *testing.T) {
	for _, key := range []string{"system.timezone", "sys.log.module"} {
		if !IsPlatformConfigKey(key) {
			t.Fatalf("%s must be maintained by the platform only", key)
		}
	}
	for _, key := range []string{BrandSystemNameKey, "upload.maxSizeMb", "upload.allowedExt", "upload.signUrlExpireSeconds", "auth.accessTokenExpireMinutes", "upload.driver", "upload.s3.endpoint"} {
		if IsPlatformConfigKey(key) {
			t.Fatalf("%s must not be a platform-wide system setting", key)
		}
	}
}
