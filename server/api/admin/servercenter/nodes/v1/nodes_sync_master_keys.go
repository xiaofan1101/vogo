package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SyncMasterKeysReq 把本地主密钥同步到缺少的在线 Server 节点：all 为 true 时补齐每台在线节点，否则只补 nodeId 这一台；
// 补的是这台节点缺的当前、历史和后台生成过的主密钥。password、code 是当前账号的密码和两步验证码。
type SyncMasterKeysReq struct {
	g.Meta   `path:"/nodes/sync-master-keys" method:"post" tags:"Server中心" summary:"同步本地主密钥到缺少的 Server 节点"`
	NodeId   int64  `json:"nodeId"`
	All      bool   `json:"all"`
	Password string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code     string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// SyncMasterKeysRes 同步结果；目标节点什么都不缺时 results 为空。
type SyncMasterKeysRes struct {
	Results []SyncResultItem `json:"results"`
}
