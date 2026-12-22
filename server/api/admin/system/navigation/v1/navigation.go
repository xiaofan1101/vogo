package v1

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
