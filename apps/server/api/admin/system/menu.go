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
	g.Meta     `path:"/edit" method:"post" tags:"菜单管理" summary:"创建或更新菜单"`
	Id         int64  `json:"id"`
	Pid        int64  `json:"pid" d:"0"`
	Name       string `json:"name" v:"required|max-length:64#菜单名称不能为空|菜单名称最长 64 个字符"`
	Title      string `json:"title" v:"required|max-length:64#菜单标题不能为空|菜单标题最长 64 个字符"`
	Path       string `json:"path" v:"max-length:255#路由地址最长 255 个字符"`
	Component  string `json:"component" v:"max-length:255#组件路径最长 255 个字符"`
	Icon       string `json:"icon" v:"max-length:128#图标最长 128 个字符"`
	Type       int    `json:"type" d:"1" v:"in:1,2,3#菜单类型无效"` // 1=目录 2=菜单 3=按钮
	AuthCode   string `json:"authCode" v:"max-length:128#权限标识最长 128 个字符"`
	Redirect   string `json:"redirect" v:"max-length:255#重定向地址最长 255 个字符"`
	HideInMenu bool   `json:"hideInMenu"`
	AffixTab   bool   `json:"affixTab"`
	// KeepAlive 缓存页面状态；Link 在新窗口打开外部地址；IframeSrc 在系统内嵌入外部页面，两者只能选一个。
	KeepAlive bool   `json:"keepAlive"`
	Link      string `json:"link" v:"max-length:512#外链地址不能超过512个字符"`
	IframeSrc string `json:"iframeSrc" v:"max-length:512#内嵌页面地址不能超过512个字符"`
	Status    int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort      int    `json:"sort" d:"0"`
	Remark    string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// MenuEditRes 菜单编辑响应
type MenuEditRes struct{}

// MenuDeleteReq 菜单删除请求
type MenuDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"菜单管理" summary:"删除菜单"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的菜单|单次批量操作最多支持 100 项"`
}

// MenuDeleteRes 菜单删除响应
type MenuDeleteRes struct{}

// MenuStatusReq 菜单状态修改请求
type MenuStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"菜单管理" summary:"修改菜单状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择菜单|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// MenuStatusRes 菜单状态修改响应
type MenuStatusRes struct{}

// MenuSortReq 同级菜单排序请求
type MenuSortReq struct {
	g.Meta `path:"/sort" method:"post" tags:"菜单管理" summary:"调整同级菜单顺序"`
	Pid    int64   `json:"pid" v:"min:0#上级菜单无效"`
	Ids    []int64 `json:"ids" v:"required|max-length:1000#请提交菜单顺序|同级菜单最多排序1000个"`
}

// MenuSortRes 同级菜单排序响应
type MenuSortRes struct{}
