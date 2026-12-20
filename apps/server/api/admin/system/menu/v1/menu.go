package v1

import (
	systemapi "vogo/api/admin/system"
)

// ListItem 菜单管理项
type ListItem struct {
	CanReorder bool `json:"canReorder"`
	systemapi.AuditInfo
	Id         int64  `json:"id,string"`
	Pid        int64  `json:"pid,string"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	Component  string `json:"component"`
	Icon       string `json:"icon"`
	Type       int    `json:"type"`
	AuthCode   string `json:"authCode"`
	Redirect   string `json:"redirect"`
	HideInMenu bool   `json:"hideInMenu"`
	AffixTab   bool   `json:"affixTab"`
	KeepAlive  bool   `json:"keepAlive"`
	Link       string `json:"link"`
	IframeSrc  string `json:"iframeSrc"`
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
	// PlatformOnly 为 true 的菜单只属于平台租户，套餐不能勾选。
	PlatformOnly bool `json:"platformOnly"`
	// TenantBaseline 为 true 的菜单是所有租户都有的基础菜单（我的套餐），套餐里固定勾选、不能取消。
	TenantBaseline bool       `json:"tenantBaseline"`
	Children       []ListItem `json:"children,omitempty"`
}

type Fields struct {
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`

	Pid        int64  `json:"pid" d:"0"`
	Name       string `json:"name" v:"required|max-length:64#menu.name_required|menu.name_too_long"`
	Title      string `json:"title" v:"required|max-length:64#menu.title_required|menu.title_too_long"`
	Path       string `json:"path" v:"max-length:255#menu.path_too_long"`
	Component  string `json:"component" v:"max-length:255#menu.component_too_long"`
	Icon       string `json:"icon" v:"max-length:128#menu.icon_too_long"`
	Type       int    `json:"type" d:"1" v:"in:1,2,3#menu.type_invalid"` // 1=目录 2=菜单 3=按钮
	AuthCode   string `json:"authCode" v:"max-length:128#menu.auth_code_too_long"`
	Redirect   string `json:"redirect" v:"max-length:255#menu.redirect_too_long"`
	HideInMenu bool   `json:"hideInMenu"`
	AffixTab   bool   `json:"affixTab"`
	// KeepAlive 缓存页面状态；Link 在新窗口打开外部地址；IframeSrc 在系统内嵌入外部页面，两者只能选一个。
	KeepAlive bool   `json:"keepAlive"`
	Link      string `json:"link" v:"max-length:512#menu.link_too_long"`
	IframeSrc string `json:"iframeSrc" v:"max-length:512#menu.iframe_src_too_long"`
	Status    int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
