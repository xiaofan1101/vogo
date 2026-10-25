package config

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// IsPlatformConfigKey 判断配置项是否影响整个服务进程，只能由平台租户维护；所有租户运行时都读取平台值。
// 存储位置与凭据由平台存储配置维护，不在系统配置里。
func IsPlatformConfigKey(key string) bool {
	def, ok := DefinitionFor(strings.TrimSpace(key))
	return ok && def.Platform
}

func newPlatformConfigError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "平台级配置只能由平台维护")
}
