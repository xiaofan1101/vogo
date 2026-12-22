package v1

// HealthChecks 是各依赖的检查结果，取值 ok 或 fail。
type HealthChecks struct {
	Database string `json:"database" dc:"数据库 SELECT 1：ok 或 fail"`
	Redis    string `json:"redis" dc:"Redis PING：ok 或 fail"`
	// MasterKey 只在本地主密钥模式下可能为 fail：本节点缺当前主密钥，而别的在线 Server 节点持有它（在 Server中心同步过来即可）。
	MasterKey string `json:"masterKey" dc:"本地主密钥：ok 或 fail（本节点缺当前主密钥而别的在线节点有）"`
}
