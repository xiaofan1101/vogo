package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq Server 节点列表
type GetListReq struct {
	g.Meta `path:"/nodes" method:"get" tags:"Server中心" summary:"Server 节点列表"`
}

// GetListRes Server 节点列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	// MasterKeyMode 是加密主密钥来源：local（本地主密钥）、kms；没配置为空。
	MasterKeyMode string `json:"masterKeyMode"`
	// MasterKeys 是本地主密钥：当前、历史、后台生成过的，以及节点上有但没登记的。
	MasterKeys []MasterKeyItem `json:"masterKeys"`
}
