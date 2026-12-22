package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// HealthReq 是就绪检查：数据库和 Redis 都可用、且本节点不缺别的节点都有的当前本地主密钥时返回 200，否则返回 503。
// 响应不经统一信封包装，正文直接是 HealthRes；不带错误详情、连接信息和版本号，失败原因只写服务端日志。
type HealthReq struct {
	g.Meta `path:"/health" method:"get" tags:"系统" summary:"就绪检查（数据库、Redis、本地主密钥）"`
}

// HealthRes 是就绪检查结果；status 为 ok 或 unavailable。
type HealthRes struct {
	Status string       `json:"status" dc:"ok：全部依赖可用；unavailable：至少一项不可用（HTTP 503）"`
	Checks HealthChecks `json:"checks"`
}
