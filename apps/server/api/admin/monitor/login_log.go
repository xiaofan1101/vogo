package monitor

import "github.com/gogf/gf/v2/frame/g"

// LoginLogListReq 登录日志列表请求
type LoginLogListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"登录日志管理" summary:"获取登录日志列表"`
	Page      int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Username  string `json:"username" v:"max-length:64#auth.username_too_long"`
	Ip        string `json:"ip" v:"max-length:64#monitor.ip_too_long"`
	Status    int    `json:"status"`
	BeginTime string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime   string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
}

// LoginLogListRes 登录日志列表响应
type LoginLogListRes struct {
	Items []LoginLogItem `json:"items"`
	Total int            `json:"total"`
}

// LoginLogItem 登录日志项
type LoginLogItem struct {
	Id        int64  `json:"id,string"`
	Username  string `json:"username"`
	Ip        string `json:"ip"`
	Location  string `json:"location"`
	Browser   string `json:"browser"`
	Os        string `json:"os"`
	Status    int    `json:"status"`
	Msg       string `json:"msg"`
	LoginTime string `json:"loginTime"`
}

// LoginLogDeleteReq 登录日志删除请求
type LoginLogDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"登录日志管理" summary:"删除登录日志"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.log_delete_ids_required|common.batch_limit"`
}

// LoginLogDeleteRes 登录日志删除响应
type LoginLogDeleteRes struct {
	LoginLogDeleteResult
}

// LoginLogCleanReq 清空登录日志请求
type LoginLogCleanReq struct {
	g.Meta `path:"/clean" method:"post" tags:"登录日志管理" summary:"清空登录日志"`
}

// LoginLogCleanRes 清空登录日志响应
type LoginLogCleanRes struct {
	LoginLogDeleteResult
}

// LoginLogDeleteResult 删除、清空登录日志的结果。
type LoginLogDeleteResult struct {
	// Deleted 是本次删除的条数。
	Deleted int `json:"deleted"`
	// Retained 是跳过未删的条数：登录失败锁定统计时长（security.login.lockMinutes）内、
	// 因用户名或密码错误计入锁定的失败记录要保留到时长结束，否则会把账号的失败计数清零。
	Retained int `json:"retained"`
}
