package monitor

import "github.com/gogf/gf/v2/frame/g"

// OperLogListReq 操作日志列表请求
type OperLogListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"操作日志管理" summary:"获取操作日志列表"`
	Page      int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Module    string `json:"module" v:"max-length:64#monitor.oper_module_invalid" dc:"模块编码，取值见模块列表接口；空表示不限"`
	Username  string `json:"username" v:"max-length:64#auth.username_too_long"`
	Status    int    `json:"status" v:"in:0,1,2,3#common.status_invalid" dc:"0不限，1成功，2失败，3结果待确认"`
	BeginTime string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime   string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
}

// OperLogListRes 操作日志列表响应
type OperLogListRes struct {
	Items []OperLogItem `json:"items"`
	Total int           `json:"total"`
}

// OperLogItem 操作日志项
type OperLogItem struct {
	Id           int64  `json:"id,string"`
	Title        string `json:"title"`
	Method       string `json:"method"`
	Url          string `json:"url"`
	Ip           string `json:"ip"`
	UserAgent    string `json:"userAgent"`
	RequestBody  string `json:"requestBody"`
	ResponseBody string `json:"responseBody"`
	ChangeDetail string `json:"changeDetail" dc:"改前、改后状态（JSON），业务在修改的同一事务里写入；没有时为空"`
	Status       int    `json:"status"`
	Duration     int    `json:"duration"`
	UserId       int64  `json:"userId,string"`
	Username     string `json:"username"`
	CreatedAt    string `json:"createdAt"`
}

// OperLogModulesReq 操作日志模块列表请求：供列表页按模块筛选。
type OperLogModulesReq struct {
	g.Meta `path:"/modules" method:"get" tags:"操作日志管理" summary:"获取操作日志模块列表"`
}

// OperLogModulesRes 操作日志模块列表响应，按后台菜单顺序排列。
type OperLogModulesRes struct {
	Items []OperLogModuleItem `json:"items"`
}

// OperLogModuleItem 操作日志的一个模块：编码和按查看人语言显示的名称。
type OperLogModuleItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// OperLogDeleteReq 操作日志删除请求
type OperLogDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"操作日志管理" summary:"删除操作日志"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.log_delete_ids_required|common.batch_limit"`
}

// OperLogDeleteRes 操作日志删除响应
type OperLogDeleteRes struct{}

// OperLogCleanReq 清空操作日志请求
type OperLogCleanReq struct {
	g.Meta `path:"/clean" method:"post" tags:"操作日志管理" summary:"清空操作日志"`
}

// OperLogCleanRes 清空操作日志响应
type OperLogCleanRes struct{}
