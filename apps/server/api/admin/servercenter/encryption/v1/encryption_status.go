package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 加密主密钥状态
type StatusReq struct {
	g.Meta `path:"/encryption/status" method:"get" tags:"Server中心" summary:"获取加密主密钥状态"`
}

// StatusRes 加密主密钥状态响应
type StatusRes struct {
	Configured bool `json:"configured"`
	// SigningKeyState 是签名密钥状态：missing（未配置主密钥）、ok、unreadable（主密钥丢失或本节点缺少主密钥文件，解不开）。
	SigningKeyState     string          `json:"signingKeyState"`
	Current             *MasterKeyItem  `json:"current"`
	History             []MasterKeyItem `json:"history"`
	ReuseSeconds        int64           `json:"reuseSeconds"`
	MaxUses             int64           `json:"maxUses"`
	CacheInitialSeconds int64           `json:"cacheInitialSeconds"`
	CacheExtendSeconds  int64           `json:"cacheExtendSeconds"`
	CacheMaxAgeSeconds  int64           `json:"cacheMaxAgeSeconds"`
	CacheMaxEntries     int             `json:"cacheMaxEntries"`
	// OnlineNodes 是在线 Server 节点数；MasterKeys 是当前、历史、后台生成过的和节点上有但没登记的本地主密钥的持有情况。
	NodeProbes  []NodeProbe           `json:"nodeProbes"`
	OnlineNodes int                   `json:"onlineNodes"`
	MasterKeys  []LocalKeyHoldingItem `json:"masterKeys"`
	// LocalKeys 是处理本次请求的节点持有的本地主密钥。
	LocalKeys []LocalKeyItem `json:"localKeys"`
	// LocalKeyDir 是处理本次请求的节点的本地主密钥目录（绝对路径）。
	LocalKeyDir string `json:"localKeyDir"`
	// Rewrap 是最近一次重新加密任务；没跑过为 null。
	Rewrap *RewrapItem `json:"rewrap"`
}
