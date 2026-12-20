package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SecurityChangesReq 安全配置变更记录；key 为空时查看当前分组配置
type SecurityChangesReq struct {
	g.Meta        `path:"/security/changes" method:"get" tags:"安全中心" summary:"获取安全配置变更记录"`
	Section       string `json:"section" v:"required|in:login-policy,ip-allowlist,ip-blocklist,network#access.forbidden|access.forbidden" dc:"登录策略、后台白名单、全局黑名单或平台网络设置"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Key           string `json:"key" v:"max-length:128#config.change_key_too_long"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// SecurityChangesRes 安全配置变更记录响应
type SecurityChangesRes struct {
	Items []ChangeItem `json:"items"`
	Total int          `json:"total"`
}
