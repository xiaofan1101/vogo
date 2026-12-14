// Package servercenter 是后台「Server中心」的接口：只给平台用，管理在运行的 Server 进程。
package servercenter

import "github.com/gogf/gf/v2/frame/g"

// ServerNodeItem 是一个 Server 节点：在运行的 Server 进程，或已退出、节点号还没被别的进程复用的（online 为 false）。
type ServerNodeItem struct {
	NodeId     int64  `json:"nodeId"`
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	PodName    string `json:"podName"`
	InstanceId string `json:"instanceId"`
	Ip         string `json:"ip"`
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	// BuiltAt 是程序的构建时间（UTC RFC3339）；不是发布构建（go run、go build）时为空。
	BuiltAt string `json:"builtAt"`
	// StartedAt、LastRenewAt 是进程启动时间和最近一次续约时间（UTC RFC3339）。
	StartedAt   string `json:"startedAt"`
	LastRenewAt string `json:"lastRenewAt"`
	Online      bool   `json:"online"`
	// Current 表示这是处理本次请求的节点。
	Current bool `json:"current"`
	// MasterKeys 是这个节点最近一次上报时持有的本地主密钥指纹；MasterKeysReportedAt 为空表示还没上报过。
	MasterKeys           []string `json:"masterKeys"`
	MasterKeysReportedAt string   `json:"masterKeysReportedAt"`
}

// ServerNodeMasterKeyItem 是一把本地主密钥：role 是 current（当前）、history（历史）、unused（后台生成、还没启用）、
// unregistered（节点上有、但不是后台生成的，不能同步）。
type ServerNodeMasterKeyItem struct {
	Fingerprint string `json:"fingerprint"`
	GeneratedAt string `json:"generatedAt"`
	Role        string `json:"role"`
}

// ServerNodeListReq Server 节点列表
type ServerNodeListReq struct {
	g.Meta `path:"/nodes" method:"get" tags:"Server中心" summary:"Server 节点列表"`
}

// ServerNodeListRes Server 节点列表响应
type ServerNodeListRes struct {
	Items []ServerNodeItem `json:"items"`
	// MasterKeyMode 是加密主密钥来源：local（本地主密钥）、kms；没配置为空。
	MasterKeyMode string `json:"masterKeyMode"`
	// MasterKeys 是本地主密钥：当前、历史、后台生成过的，以及节点上有但没登记的。
	MasterKeys []ServerNodeMasterKeyItem `json:"masterKeys"`
}

// ServerNodeSyncMasterKeysReq 把本地主密钥同步到缺少的在线 Server 节点：all 为 true 时补齐每台在线节点，否则只补 nodeId 这一台；
// 补的是这台节点缺的当前、历史和后台生成过的主密钥。password、code 是当前账号的密码和两步验证码。
type ServerNodeSyncMasterKeysReq struct {
	g.Meta   `path:"/nodes/sync-master-keys" method:"post" tags:"Server中心" summary:"同步本地主密钥到缺少的 Server 节点"`
	NodeId   int64  `json:"nodeId"`
	All      bool   `json:"all"`
	Password string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code     string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// ServerNodeSyncResultItem 是一台目标节点上一把主密钥的同步结果：status 是 synced、already、failed、unconfirmed，message 是对应提示。
type ServerNodeSyncResultItem struct {
	NodeId      int64  `json:"nodeId"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status"`
	Message     string `json:"message"`
}

// ServerNodeSyncMasterKeysRes 同步结果；目标节点什么都不缺时 results 为空。
type ServerNodeSyncMasterKeysRes struct {
	Results []ServerNodeSyncResultItem `json:"results"`
}
