package member

import "github.com/gogf/gf/v2/frame/g"

type TenantMemberSetGroupReq struct {
	g.Meta    `path:"/group/set-members" method:"post" tags:"会员分组" summary:"批量调整会员分组"`
	MemberIds []int64 `json:"memberIds" v:"required|max-length:100#member.member_required|common.batch_limit"`
	GroupId   int64   `json:"groupId"`
}

type TenantMemberSetGroupRes struct{}

type TenantMemberGroupListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta   `path:"/group/list" method:"get" tags:"会员分组" summary:"获取会员分组"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status   int    `json:"status" d:"-1"`
}

type TenantMemberGroupListRes struct {
	Items []TenantMemberGroupItem `json:"items"`
	Total int                     `json:"total"`
}

type TenantMemberGroupItem struct {
	AuditInfo
	Id      int64    `json:"id,string"`
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Status  int      `json:"status"`
	Sort    int      `json:"sort"`
	Remark  string   `json:"remark"`
	MenuIds []string `json:"menuIds"`
}

type TenantMemberGroupSaveReq struct {
	g.Meta  `path:"/group/save" method:"post" tags:"会员分组" summary:"保存会员分组"`
	Id      int64   `json:"id" v:"min:0#member.record_id_invalid"`
	Name    string  `json:"name" v:"required|max-length:100#member.group_name_required|member.group_name_too_long"`
	Code    string  `json:"code" v:"required|max-length:64#member.group_code_required|member.group_code_too_long"`
	Status  int     `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort    *int    `json:"sort"`
	Remark  string  `json:"remark" v:"max-length:500#common.remark_too_long"`
	MenuIds []int64 `json:"menuIds" v:"max-length:1000#member.menus_too_many"`
}

type TenantMemberGroupSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberGroupDeleteReq struct {
	g.Meta `path:"/group/delete" method:"post" tags:"会员分组" summary:"删除会员分组"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.groups_required|common.batch_limit"`
}

type TenantMemberGroupDeleteRes struct{}

type TenantMemberGroupStatusReq struct {
	g.Meta `path:"/group/status" method:"post" tags:"会员分组" summary:"修改会员分组状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.groups_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type TenantMemberGroupStatusRes struct{}

type TenantMemberMenuListReq struct {
	g.Meta `path:"/menu/list" method:"get" tags:"会员菜单" summary:"获取会员菜单"`
}

type TenantMemberMenuListRes struct {
	Items []TenantMemberMenuItem `json:"items"`
}

type TenantMemberMenuItem struct {
	AuditInfo
	Id       int64  `json:"id,string"`
	Pid      int64  `json:"pid,string"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Icon     string `json:"icon"`
	MenuType string `json:"menuType"`
	External bool   `json:"external"`
	Status   int    `json:"status"`
	Sort     int    `json:"sort"`
	Remark   string `json:"remark"`
}

type TenantMemberMenuSaveReq struct {
	g.Meta   `path:"/menu/save" method:"post" tags:"会员菜单" summary:"保存会员菜单"`
	Id       int64  `json:"id" v:"min:0#member.record_id_invalid"`
	Pid      int64  `json:"pid"`
	Name     string `json:"name" v:"required|max-length:100#member.menu_name_required|member.menu_name_too_long"`
	Path     string `json:"path" v:"required|max-length:512#member.menu_path_required|member.menu_path_too_long"`
	Icon     string `json:"icon" v:"max-length:100#member.menu_icon_too_long"`
	MenuType string `json:"menuType" d:"menu" v:"in:menu,link#member.menu_type_invalid"`
	External bool   `json:"external"`
	Status   int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type TenantMemberMenuSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberMenuDeleteReq struct {
	g.Meta `path:"/menu/delete" method:"post" tags:"会员菜单" summary:"删除会员菜单"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.menus_required|common.batch_limit"`
}

type TenantMemberMenuDeleteRes struct{}

type TenantMemberMenuStatusReq struct {
	g.Meta `path:"/menu/status" method:"post" tags:"会员菜单" summary:"修改会员菜单状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.menus_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type TenantMemberMenuStatusRes struct{}

type TenantMemberBalanceAdjustReq struct {
	g.Meta   `path:"/balance/adjust" method:"post" tags:"会员资金" summary:"调整会员资金"`
	MemberId int64  `json:"memberId" v:"required#member.id_required"`
	Amount   int64  `json:"amount" v:"required#member.balance_amount_required"`
	BizNo    string `json:"bizNo" v:"required|max-length:128#member.biz_no_required|member.biz_no_too_long"`
	Reason   string `json:"reason" v:"required|max-length:500#member.reason_required|member.reason_too_long"`
}

type TenantMemberBalanceAdjustRes struct{}

type TenantMemberBalanceLogListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Username      string `json:"username" v:"max-length:200#member.filter_too_long"`
	BizNo         string `json:"bizNo" v:"max-length:200#member.filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta     `path:"/balance-log/list" method:"get" tags:"会员资金" summary:"获取会员资金流水"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	MemberId   int64  `json:"memberId"`
	ChangeType string `json:"changeType" v:"max-length:32#member.change_type_too_long"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type TenantMemberBalanceLogListRes struct {
	Items       []TenantMemberBalanceLogItem `json:"items"`
	Total       int                          `json:"total"`
	TotalCapped bool                         `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type TenantMemberBalanceLogItem struct {
	Id            int64  `json:"id,string"`
	MemberId      int64  `json:"memberId,string"`
	Username      string `json:"username"`
	ChangeType    string `json:"changeType"`
	Amount        int64  `json:"amount"`
	BeforeBalance int64  `json:"beforeBalance"`
	AfterBalance  int64  `json:"afterBalance"`
	BizNo         string `json:"bizNo"`
	Reason        string `json:"reason"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedAt     string `json:"createdAt"`
}

type TenantMemberCheckinListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#member.checkin_from_invalid" dc:"签到时间下界（含），带时区的 RFC3339 时间戳"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#member.checkin_to_invalid" dc:"签到时间上界（不含），带时区的 RFC3339 时间戳"`
	g.Meta        `path:"/checkin/list" method:"get" tags:"会员签到" summary:"获取会员签到记录"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	MemberId      int64  `json:"memberId"`
	BeginDate     string `json:"beginDate" v:"max-length:40#member.checkin_begin_date_invalid"`
	EndDate       string `json:"endDate" v:"max-length:40#member.checkin_end_date_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type TenantMemberCheckinListRes struct {
	Items       []TenantMemberCheckinItem `json:"items"`
	Total       int                       `json:"total"`
	TotalCapped bool                      `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type TenantMemberCheckinItem struct {
	Id           int64  `json:"id,string"`
	MemberId     int64  `json:"memberId,string"`
	Username     string `json:"username"`
	CheckinDate  string `json:"checkinDate"`
	RewardPoints int64  `json:"rewardPoints"`
	CreatedAt    string `json:"createdAt"`
}

type TenantMemberNoticeListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta     `path:"/notice/list" method:"get" tags:"会员通知" summary:"获取会员通知"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword    string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status     int    `json:"status" d:"-1"`
	TargetType string `json:"targetType" v:"max-length:16#member.notice_target_filter_invalid"`
}

type TenantMemberNoticeListRes struct {
	Items []TenantMemberNoticeItem `json:"items"`
	Total int                      `json:"total"`
}

type TenantMemberNoticeItem struct {
	AuditInfo
	Id             int64    `json:"id,string"`
	Title          string   `json:"title"`
	Content        string   `json:"content"`
	TargetType     string   `json:"targetType"`
	TargetIds      []string `json:"targetIds"`
	Status         int      `json:"status"`
	PublishedAt    string   `json:"publishedAt"`
	Remark         string   `json:"remark"`
	RecipientCount int      `json:"recipientCount"`
	ReadCount      int      `json:"readCount"`
}

type TenantMemberNoticeSaveReq struct {
	g.Meta     `path:"/notice/save" method:"post" tags:"会员通知" summary:"保存会员通知"`
	Id         int64   `json:"id" v:"min:0#member.record_id_invalid"`
	Title      string  `json:"title" v:"required|max-length:200#member.notice_title_required|member.notice_title_too_long"`
	Content    string  `json:"content" v:"required|max-length:20000#member.notice_content_required|member.notice_content_too_long"`
	TargetType string  `json:"targetType" v:"required|in:all,groups,members#member.notice_target_type_required|member.notice_target_type_invalid"`
	TargetIds  []int64 `json:"targetIds" v:"max-length:1000#member.notice_targets_too_many"`
	Status     int     `json:"status" d:"2" v:"in:1,2#common.status_invalid"`
	Remark     string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type TenantMemberNoticeSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberNoticeDeleteReq struct {
	g.Meta `path:"/notice/delete" method:"post" tags:"会员通知" summary:"删除会员通知"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.notices_required|common.batch_limit"`
}

type TenantMemberNoticeDeleteRes struct{}

type TenantMemberNoticeStatusReq struct {
	g.Meta `path:"/notice/status" method:"post" tags:"会员通知" summary:"修改会员通知状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit" dc:"启用仅限单条，停用可批量操作"`
	Status int     `json:"status" v:"in:1,2#common.status_invalid"`
}

type TenantMemberNoticeStatusRes struct{}

type TenantMemberNoticeRecipientListReq struct {
	g.Meta     `path:"/notice/recipients" method:"get" tags:"会员通知" summary:"获取会员通知收件记录"`
	ExactTotal bool   `json:"exactTotal"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	NoticeId   int64  `json:"noticeId" v:"required#member.notice_id_required"`
	IsRead     string `json:"isRead" v:"max-length:8#member.read_filter_invalid"`
}

type TenantMemberNoticeRecipientListRes struct {
	TotalCapped bool                              `json:"totalCapped"`
	Items       []TenantMemberNoticeRecipientItem `json:"items"`
	Total       int                               `json:"total"`
}

type TenantMemberNoticeRecipientItem struct {
	MemberId  int64  `json:"memberId,string"`
	Username  string `json:"username"`
	IsRead    bool   `json:"isRead"`
	ReadAt    string `json:"readAt"`
	CreatedAt string `json:"createdAt"`
}

type TenantMemberMenuSortReq struct {
	g.Meta      `path:"/menu/sort" method:"post" tags:"会员菜单" summary:"调整同级会员菜单顺序"`
	Pid         int64   `json:"pid" v:"min:0#menu.parent_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
	OriginalIds []int64 `json:"originalIds" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
}
type TenantMemberMenuSortRes struct{}
