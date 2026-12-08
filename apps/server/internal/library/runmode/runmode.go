// Package runmode 判断进程是否运行在生产模式。
//
// GoFrame 的生产模式名是 product，部署时也常写成 production。拒绝默认密钥、关闭接口文档和代码生成等
// 生产检查都要用这里的同一个判断，否则只认其中一种写法的检查会被另一种写法绕过。
package runmode

import (
	"strings"

	"github.com/gogf/gf/v2/util/gmode"
)

// IsProduct 报告运行模式 mode 是否为生产模式，不区分大小写，忽略首尾空白。
func IsProduct(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case gmode.PRODUCT, "production":
		return true
	default:
		return false
	}
}
