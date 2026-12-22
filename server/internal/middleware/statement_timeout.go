package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/tenancy"
)

// RequestStatementTimeout 标记 HTTP 请求的上下文：请求事务和服务在请求里开启的租户事务都设置语句超时，没有例外。
// 耗时长的平台维护操作（备份、删除租户前的归档、恢复、存储迁移、导出）都在后台任务里执行；后台定时任务、worker 不经过 HTTP 中间件，不受影响。
func RequestStatementTimeout(r *ghttp.Request) {
	r.SetCtx(tenancy.WithRequestStatementTimeout(r.GetCtx()))
	r.Middleware.Next()
}
