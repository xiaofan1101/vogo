package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 用户列表请求
type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Phone         string `json:"phone" v:"max-length:200#user.phone_filter_too_long"`
	Email         string `json:"email" v:"max-length:200#user.email_filter_too_long"`
	RoleId        int64  `json:"roleId" v:"min:0#user.role_filter_invalid"`
	LockedState   string `json:"lockedState" v:"in:locked,unlocked#user.locked_state_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"用户管理" summary:"获取用户列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Username      string `json:"username" v:"max-length:64#auth.username_too_long"`
	RealName      string `json:"realName" v:"max-length:64#user.real_name_too_long"`
	DeptId        int64  `json:"deptId"`
	Status        int    `json:"status"`
}

// GetListRes 用户列表响应
type GetListRes struct {
	SearchableFields []string `json:"searchableFields"`
	Items            []Item   `json:"items"`
	Total            int      `json:"total"`
}
