package v1

import "github.com/gogf/gf/v2/frame/g"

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

// HealthChecks 是各依赖的检查结果，取值 ok 或 fail。
type HealthChecks struct {
	Database string `json:"database" dc:"数据库 SELECT 1：ok 或 fail"`
	Redis    string `json:"redis" dc:"Redis PING：ok 或 fail"`
	// MasterKey 只在本地主密钥模式下可能为 fail：本节点缺当前主密钥，而别的在线 Server 节点持有它（在 Server 中心同步过来即可）。
	MasterKey string `json:"masterKey" dc:"本地主密钥：ok 或 fail（本节点缺当前主密钥而别的在线节点有）"`
}

// LiveReq 是存活检查：进程能处理请求就返回 200，不检查任何依赖。
type LiveReq struct {
	g.Meta `path:"/health/live" method:"get" tags:"系统" summary:"存活检查"`
}

// LiveRes 是存活检查结果，status 固定为 ok。
type LiveRes struct {
	Status string `json:"status" dc:"固定为 ok"`
}
