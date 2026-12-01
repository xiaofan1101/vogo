package member

import "github.com/gogf/gf/v2/frame/g"

type TenantMemberSetGroupReq struct {
	g.Meta    `path:"/group/set-members" method:"post" tags:"会员分组" summary:"批量调整会员分组"`
	MemberIds []int64 `json:"memberIds" v:"required|max-length:100#请选择会员|单次批量操作最多支持100项"`
	GroupId   int64   `json:"groupId"`
}

type TenantMemberSetGroupRes struct{}

type TenantMemberGroupListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/group/list" method:"get" tags:"会员分组" summary:"获取会员分组"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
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
	Id      int64   `json:"id" v:"min:0#ID 无效"`
	Name    string  `json:"name" v:"required|max-length:100#分组名称不能为空|分组名称过长"`
	Code    string  `json:"code" v:"required|max-length:64#分组编码不能为空|分组编码过长"`
	Status  int     `json:"status" d:"1" v:"in:1,2"`
	Sort    int     `json:"sort"`
	Remark  string  `json:"remark" v:"max-length:500#备注不能超过500个字符"`
	MenuIds []int64 `json:"menuIds" v:"max-length:1000#会员菜单最多选择1000个"`
}

type TenantMemberGroupSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberGroupDeleteReq struct {
	g.Meta `path:"/group/delete" method:"post" tags:"会员分组" summary:"删除会员分组"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员分组|单次批量操作最多支持100项"`
}

type TenantMemberGroupDeleteRes struct{}

type TenantMemberGroupStatusReq struct {
	g.Meta `path:"/group/status" method:"post" tags:"会员分组" summary:"修改会员分组状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员分组|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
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
	Id       int64  `json:"id" v:"min:0#ID 无效"`
	Pid      int64  `json:"pid"`
	Name     string `json:"name" v:"required|max-length:100"`
	Path     string `json:"path" v:"required|max-length:512"`
	Icon     string `json:"icon" v:"max-length:100"`
	MenuType string `json:"menuType" d:"menu" v:"in:menu,link"`
	External bool   `json:"external"`
	Status   int    `json:"status" d:"1" v:"in:1,2"`
	Sort     int    `json:"sort"`
	Remark   string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

type TenantMemberMenuSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberMenuDeleteReq struct {
	g.Meta `path:"/menu/delete" method:"post" tags:"会员菜单" summary:"删除会员菜单"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员菜单|单次批量操作最多支持100项"`
}

type TenantMemberMenuDeleteRes struct{}

type TenantMemberMenuStatusReq struct {
	g.Meta `path:"/menu/status" method:"post" tags:"会员菜单" summary:"修改会员菜单状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员菜单|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type TenantMemberMenuStatusRes struct{}

type TenantMemberBalanceAdjustReq struct {
	g.Meta   `path:"/balance/adjust" method:"post" tags:"会员资金" summary:"调整会员资金"`
	MemberId int64  `json:"memberId" v:"required#会员 ID 不能为空"`
	Amount   int64  `json:"amount" v:"required#资金变更额不能为空"`
	BizNo    string `json:"bizNo" v:"required|max-length:128#业务号不能为空|业务号过长"`
	Reason   string `json:"reason" v:"required|max-length:500#原因不能为空|原因过长"`
}

type TenantMemberBalanceAdjustRes struct{}

type TenantMemberBalanceLogListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Username    string `json:"username" v:"max-length:200"`
	BizNo       string `json:"bizNo" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta     `path:"/balance-log/list" method:"get" tags:"会员资金" summary:"获取会员资金流水"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	MemberId   int64  `json:"memberId"`
	ChangeType string `json:"changeType" v:"max-length:32#变动类型不能超过32个字符"`
}

type TenantMemberBalanceLogListRes struct {
	Items []TenantMemberBalanceLogItem `json:"items"`
	Total int                          `json:"total"`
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
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#签到开始时间格式无效" dc:"签到时间下界（含），带时区的 RFC3339 时间戳"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#签到结束时间格式无效" dc:"签到时间上界（不含），带时区的 RFC3339 时间戳"`
	g.Meta      `path:"/checkin/list" method:"get" tags:"会员签到" summary:"获取会员签到记录"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	MemberId    int64  `json:"memberId"`
	BeginDate   string `json:"beginDate" v:"max-length:40#签到开始日期格式无效"`
	EndDate     string `json:"endDate" v:"max-length:40#签到结束日期格式无效"`
}

type TenantMemberCheckinListRes struct {
	Items []TenantMemberCheckinItem `json:"items"`
	Total int                       `json:"total"`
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
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta     `path:"/notice/list" method:"get" tags:"会员通知" summary:"获取会员通知"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Keyword    string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	Status     int    `json:"status" d:"-1"`
	TargetType string `json:"targetType" v:"max-length:16#通知目标类型无效"`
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
	Sort           int      `json:"sort"`
	Remark         string   `json:"remark"`
	RecipientCount int      `json:"recipientCount"`
	ReadCount      int      `json:"readCount"`
}

type TenantMemberNoticeSaveReq struct {
	g.Meta     `path:"/notice/save" method:"post" tags:"会员通知" summary:"保存会员通知"`
	Id         int64   `json:"id" v:"min:0#ID 无效"`
	Title      string  `json:"title" v:"required|max-length:200"`
	Content    string  `json:"content" v:"required|max-length:20000"`
	TargetType string  `json:"targetType" v:"required|in:all,groups,members"`
	TargetIds  []int64 `json:"targetIds" v:"max-length:1000#通知目标最多选择1000个"`
	Status     int     `json:"status" d:"2" v:"in:1,2"`
	Sort       int     `json:"sort"`
	Remark     string  `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

type TenantMemberNoticeSaveRes struct {
	Id int64 `json:"id,string"`
}

type TenantMemberNoticeDeleteReq struct {
	g.Meta `path:"/notice/delete" method:"post" tags:"会员通知" summary:"删除会员通知"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员通知|单次批量操作最多支持100项"`
}

type TenantMemberNoticeDeleteRes struct{}

type TenantMemberNoticeStatusReq struct {
	g.Meta `path:"/notice/status" method:"post" tags:"会员通知" summary:"修改会员通知状态"`
	Id     int64 `json:"id" v:"required"`
	Status int   `json:"status" v:"in:1,2"`
}

type TenantMemberNoticeStatusRes struct{}

type TenantMemberNoticeRecipientListReq struct {
	g.Meta   `path:"/notice/recipients" method:"get" tags:"会员通知" summary:"获取会员通知收件记录"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	NoticeId int64  `json:"noticeId" v:"required"`
	IsRead   string `json:"isRead" v:"max-length:8#已读状态筛选值无效"`
}

type TenantMemberNoticeRecipientListRes struct {
	Items []TenantMemberNoticeRecipientItem `json:"items"`
	Total int                               `json:"total"`
}

type TenantMemberNoticeRecipientItem struct {
	MemberId  int64  `json:"memberId,string"`
	Username  string `json:"username"`
	IsRead    bool   `json:"isRead"`
	ReadAt    string `json:"readAt"`
	CreatedAt string `json:"createdAt"`
}
