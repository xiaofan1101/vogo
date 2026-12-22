package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type GetOneReq struct {
	g.Meta `path:"/bot" method:"get" tags:"流程中心" summary:"查询流程机器人，不返回密钥"`
}

type GetOneRes struct {
	Id     int64           `json:"id,string" dc:"还没配置时为 0"`
	Status int             `json:"status"`
	Config *bot.ConfigView `json:"config" dc:"还没配置时为空"`

	AdminOrigin string `json:"adminOrigin" dc:"私信里「查看流程」链接用的后台地址，没有时私信不带链接"`
}
