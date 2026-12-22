package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type MenusReq struct {
	g.Meta `path:"/member/menus" method:"get" tags:"会员中心" summary:"获取会员菜单" auth:"memberSession"`
}

type MenusRes struct {
	Items []MenuItem `json:"items"`
}
