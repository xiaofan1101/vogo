package system

import "github.com/gogf/gf/v2/frame/g"

// AppConfigListReq 应用配置列表请求
type AppConfigListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"应用配置" summary:"获取应用配置列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	ConfigKey string `json:"configKey"`
}

// AppConfigListRes 应用配置列表响应
type AppConfigListRes struct {
	Items []AppConfigItem `json:"items"`
	Total int             `json:"total"`
}

// AppConfigItem 应用配置项
type AppConfigItem struct {
	AuditInfo
	Id          int64  `json:"id,string"`
	ConfigKey   string `json:"configKey"`
	ConfigValue string `json:"configValue"`
	ValueType   string `json:"valueType"`
	Status      int    `json:"status"`
	Sort        int    `json:"sort"`
	Remark      string `json:"remark"`
}

// AppConfigEditReq 应用配置编辑请求
type AppConfigEditReq struct {
	g.Meta      `path:"/edit" method:"post" tags:"应用配置" summary:"创建或更新应用配置项"`
	Id          int64  `json:"id"`
	ConfigKey   string `json:"configKey" v:"required#配置键不能为空"`
	ConfigValue string `json:"configValue"`
	ValueType   string `json:"valueType" d:"string"`
	Status      int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort        int    `json:"sort" d:"0"`
	Remark      string `json:"remark"`
}

// AppConfigEditRes 应用配置编辑响应
type AppConfigEditRes struct{}

// AppConfigDeleteReq 应用配置删除请求
type AppConfigDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"应用配置" summary:"删除应用配置项"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的配置"`
}

// AppConfigDeleteRes 应用配置删除响应
type AppConfigDeleteRes struct{}

// AppConfigStatusReq 应用配置状态修改请求
type AppConfigStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"应用配置" summary:"修改应用配置状态"`
	Ids    []int64 `json:"ids" v:"required#请选择应用配置"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// AppConfigStatusRes 应用配置状态修改响应
type AppConfigStatusRes struct{}

// AppConfigGetByKeyReq 根据键获取应用配置值请求
type AppConfigGetByKeyReq struct {
	g.Meta    `path:"/key" method:"get" tags:"应用配置" summary:"根据键获取应用配置值"`
	ConfigKey string `json:"configKey" v:"required#配置键不能为空"`
}

// AppConfigGetByKeyRes 根据键获取应用配置值响应
type AppConfigGetByKeyRes struct {
	Value string `json:"value"`
}
