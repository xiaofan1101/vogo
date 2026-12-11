// Package runmode 决定和判断进程的运行模式。
//
// 运行模式由配置文件的 system.mode 决定（Apply 在启动最开始读取），不读环境变量：发布包里打进的是哪个环境的配置，
// 就按那份配置的模式运行。GoFrame 的生产模式名是 product，配置里也可以写 production；拒绝默认密钥、关闭接口文档和
// 代码生成等生产检查都用 IsProduct 同一个判断，否则只认其中一种写法的检查会被另一种写法绕过。
package runmode

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/gmode"
)

// ConfigKey 是配置文件里决定运行模式的配置项。
const ConfigKey = "system.mode"

// IsProduct 报告运行模式 mode 是否为生产模式，不区分大小写，忽略首尾空白。
func IsProduct(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case gmode.PRODUCT, "production":
		return true
	default:
		return false
	}
}

// FromConfigValue 把配置文件里 system.mode 的值换成 GoFrame 的运行模式：develop、testing、product（production 同 product）。
// 没写时按 product：配置里忘了写模式也照样打开生产检查，不会悄悄放开代码生成等开发功能。写了不认识的值返回错误。
func FromConfigValue(value string) (string, error) {
	switch normalized := strings.ToLower(strings.TrimSpace(value)); normalized {
	case "":
		return gmode.PRODUCT, nil
	case gmode.DEVELOP, gmode.TESTING, gmode.PRODUCT:
		return normalized, nil
	case "production":
		return gmode.PRODUCT, nil
	default:
		return "", gerror.Newf("配置项 %s 只能是 develop、testing 或 product，当前是 %q", ConfigKey, value)
	}
}

// Apply 读配置文件的 system.mode，设为 GoFrame 的运行模式并返回。必须在任何地方读取运行模式之前调用（main 最开始）。
func Apply(ctx context.Context, cfg *gcfg.Config) (string, error) {
	value, err := cfg.Get(ctx, ConfigKey, "")
	if err != nil {
		return "", gerror.Wrapf(err, "读取配置项 %s 失败", ConfigKey)
	}
	mode, err := FromConfigValue(value.String())
	if err != nil {
		return "", err
	}
	gmode.Set(mode)
	return mode, nil
}
