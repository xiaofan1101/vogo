package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

// DevToolsInDevelopOnly 只在开发模式（system.mode: develop）放行代码生成接口。代码生成会在服务器上改写源码、执行 gf gen dao
// 并建表；测试和生产环境运行的是编译好的程序，既不应改动也无法使用这些源码，代码应在开发环境生成后随版本发布。
func DevToolsInDevelopOnly(r *ghttp.Request) {
	if !canUseDevTools(gmode.Mode()) {
		r.SetError(inputerror.New(consts.CodeNoPermission, "devtool.develop_only"))
		return
	}
	r.Middleware.Next()
}

func canUseDevTools(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), gmode.DEVELOP)
}
