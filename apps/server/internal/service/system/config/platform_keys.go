package config

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// platformConfigKeys 影响整个服务进程或平台存储，只能由平台租户维护；所有租户运行时都读取平台值。
var platformConfigKeys = map[string]struct{}{
	"system.timezone":  {},
	"sys.log.module":   {},
	"upload.driver":    {},
	"upload.localPath": {},
}

// platformConfigKeyPrefixes 是对象存储连接配置；租户改写会让平台凭据请求租户指定的地址。
var platformConfigKeyPrefixes = []string{"upload.s3.", "upload.minio.", "upload.oss."}

// IsPlatformConfigKey 判断配置项是否只能由平台维护。
func IsPlatformConfigKey(key string) bool {
	key = strings.TrimSpace(key)
	if _, ok := platformConfigKeys[key]; ok {
		return true
	}
	for _, prefix := range platformConfigKeyPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func newPlatformConfigError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "平台级配置只能由平台维护")
}
