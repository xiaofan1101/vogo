package system

import "github.com/gogf/gf/v2/frame/g"

// GetAllMenusReq 获取用户菜单树请求（前端动态路由用）
type GetAllMenusReq struct {
	g.Meta `path:"/all" method:"get" tags:"菜单" summary:"获取用户菜单树"`
}

// GetAllMenusRes 用户菜单树响应
type GetAllMenusRes []MenuItem

// MenuItem 菜单项（前端路由格式）
type MenuItem struct {
	Id        int64      `json:"id,string"`
	Pid       int64      `json:"pid,string"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	Component string     `json:"component"`
	Redirect  string     `json:"redirect,omitempty"`
	Meta      MenuMeta   `json:"meta"`
	Children  []MenuItem `json:"children,omitempty"`
}

// MenuMeta 菜单元数据
type MenuMeta struct {
	Title      string `json:"title"`
	Icon       string `json:"icon,omitempty"`
	HideInMenu bool   `json:"hideInMenu,omitempty"`
	AffixTab   bool   `json:"affixTab,omitempty"`
	KeepAlive  bool   `json:"keepAlive,omitempty"`
	Link       string `json:"link,omitempty"`
	IframeSrc  string `json:"iframeSrc,omitempty"`
	AuthCode   string `json:"authCode,omitempty"`
	Order      int    `json:"order"`
}

// MenuListReq 菜单管理列表请求（后台管理用）
type MenuListReq struct {
	g.Meta `path:"/list" method:"get" tags:"菜单管理" summary:"获取菜单管理树"`
}

// MenuListRes 菜单管理列表响应（树结构）
type MenuListRes []MenuListItem

// MenuListItem 菜单管理项
type MenuListItem struct {
	CanReorder bool `json:"canReorder"`
	AuditInfo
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
	TenantBaseline bool           `json:"tenantBaseline"`
	Children       []MenuListItem `json:"children,omitempty"`
}

// MenuEditReq 菜单编辑请求（创建/更新）
type MenuEditReq struct {
	g.Meta       `path:"/edit" method:"post" tags:"菜单管理" summary:"创建或更新菜单"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Id           int64  `json:"id"`
	Pid          int64  `json:"pid" d:"0"`
	Name         string `json:"name" v:"required|max-length:64#menu.name_required|menu.name_too_long"`
	Title        string `json:"title" v:"required|max-length:64#menu.title_required|menu.title_too_long"`
	Path         string `json:"path" v:"max-length:255#menu.path_too_long"`
	Component    string `json:"component" v:"max-length:255#menu.component_too_long"`
	Icon         string `json:"icon" v:"max-length:128#menu.icon_too_long"`
	Type         int    `json:"type" d:"1" v:"in:1,2,3#menu.type_invalid"` // 1=目录 2=菜单 3=按钮
	AuthCode     string `json:"authCode" v:"max-length:128#menu.auth_code_too_long"`
	Redirect     string `json:"redirect" v:"max-length:255#menu.redirect_too_long"`
	HideInMenu   bool   `json:"hideInMenu"`
	AffixTab     bool   `json:"affixTab"`
	// KeepAlive 缓存页面状态；Link 在新窗口打开外部地址；IframeSrc 在系统内嵌入外部页面，两者只能选一个。
	KeepAlive bool   `json:"keepAlive"`
	Link      string `json:"link" v:"max-length:512#menu.link_too_long"`
	IframeSrc string `json:"iframeSrc" v:"max-length:512#menu.iframe_src_too_long"`
	Status    int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// MenuEditRes 菜单编辑响应
type MenuEditRes struct{}

// MenuDeleteReq 菜单删除请求
type MenuDeleteReq struct {
	g.Meta       `path:"/delete" method:"post" tags:"菜单管理" summary:"删除菜单"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#menu.delete_ids_required|common.batch_limit"`
}

// MenuDeleteRes 菜单删除响应
type MenuDeleteRes struct{}

// MenuStatusReq 菜单状态修改请求
type MenuStatusReq struct {
	g.Meta       `path:"/status" method:"post" tags:"菜单管理" summary:"修改菜单状态"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#menu.ids_required|common.batch_limit"`
	Status       int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// MenuStatusRes 菜单状态修改响应
type MenuStatusRes struct{}

// MenuSortReq 同级菜单排序请求
type MenuSortReq struct {
	OriginalIds []int64 `json:"originalIds" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
	g.Meta      `path:"/sort" method:"post" tags:"菜单管理" summary:"调整同级菜单顺序"`
	Pid         int64   `json:"pid" v:"min:0#menu.parent_invalid"`
	Ids         []int64 `json:"ids" v:"required|max-length:1000#menu.sort_ids_required|menu.sort_too_many"`
}

// MenuSortRes 同级菜单排序响应
type MenuSortRes struct{}
