package system

import "github.com/gogf/gf/v2/frame/g"

// ConfigListReq 系统配置列表请求
type ConfigListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"系统配置管理" summary:"获取系统配置列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Name      string `json:"name"`
	Key       string `json:"key"`
	GroupName string `json:"groupName"`
}

// ConfigListRes 系统配置列表响应
type ConfigListRes struct {
	Items []ConfigItem `json:"items"`
	Total int          `json:"total"`
}

// ConfigItem 系统配置项
type ConfigItem struct {
	Id        int64  `json:"id,string"`
	GroupName string `json:"groupName"`
	Name      string `json:"name"`
	Key       string `json:"key"`
	Value     string `json:"value"`
	Type      string `json:"type"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"createdAt"`
}

// ConfigEditReq 系统配置编辑请求（创建/更新）
type ConfigEditReq struct {
	g.Meta    `path:"/edit" method:"post" tags:"系统配置管理" summary:"创建或更新系统配置"`
	Id        int64  `json:"id"`
	GroupName string `json:"groupName" d:"default"`
	Name      string `json:"name" v:"required#配置名称不能为空"`
	Key       string `json:"key" v:"required#配置键不能为空"`
	Value     string `json:"value"`
	Type      string `json:"type" d:"string"`
	Status    int    `json:"status" d:"1"`
	Sort      int    `json:"sort" d:"0"`
	Remark    string `json:"remark"`
}

// ConfigEditRes 系统配置编辑响应
type ConfigEditRes struct{}

// ConfigDeleteReq 系统配置删除请求
type ConfigDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"系统配置管理" summary:"删除系统配置"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的配置"`
}

// ConfigDeleteRes 系统配置删除响应
type ConfigDeleteRes struct{}

// ConfigGetByKeyReq 根据键获取配置值请求
type ConfigGetByKeyReq struct {
	g.Meta `path:"/key" method:"get" tags:"系统配置管理" summary:"根据键获取配置值"`
	Key    string `json:"key" v:"required#配置键不能为空"`
}

// ConfigGetByKeyRes 根据键获取配置值响应
type ConfigGetByKeyRes struct {
	Value string `json:"value"`
}
