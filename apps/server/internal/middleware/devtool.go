package middleware

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/runmode"
)

// DevToolsOutsideProduction 只在非生产模式放行代码生成接口。代码生成会在服务器上改写源码、执行 gf gen dao 并建表，
// 生产环境运行的是编译好的程序，既不应改动也无法使用这些源码；代码应在开发环境生成后随版本发布。
func DevToolsOutsideProduction(r *ghttp.Request) {
	if !canUseDevTools(gmode.Mode()) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "生产环境不提供代码生成，请在开发环境生成代码后随版本发布"))
		return
	}
	r.Middleware.Next()
}

func canUseDevTools(mode string) bool {
	return !runmode.IsProduct(mode)
}
