package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/tenancy"
)

// statementTimeoutExemptRoutes 是在 HTTP 请求里同步执行、单条语句可能合理超过 tenancy.RequestStatementTimeout 的平台维护操作。
// 配置长轮询的发布观察者、存储迁移、导出和备份导出都在后台 worker 或独立上下文里执行，不经过这里，不需要豁免。
var statementTimeoutExemptRoutes = map[string]string{
	"POST /api/v1/admin/platform/backup/restore": "恢复在请求内按表清理并写入整个租户的数据，大租户的单条语句可能超过上限",
	"POST /api/v1/admin/platform/tenant/delete":  "删除前在请求内同步归档整个租户，归档按表读取全部数据",
}

// RequestStatementTimeout 标记 HTTP 请求的上下文：请求事务和服务在请求里开启的租户事务都设置语句超时。
// 后台定时任务、worker 不经过 HTTP 中间件，不受影响。
func RequestStatementTimeout(r *ghttp.Request) {
	if method, route, ok := boundAPIRoute(r); ok {
		if _, exempt := statementTimeoutExemptRoutes[method+" "+route]; exempt {
			r.Middleware.Next()
			return
		}
	}
	r.SetCtx(tenancy.WithRequestStatementTimeout(r.GetCtx()))
	r.Middleware.Next()
}
