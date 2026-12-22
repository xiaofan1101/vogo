package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type CreateGroupReq struct {
	g.Meta `path:"/create-group" method:"post" transaction:"service" tags:"机器人" summary:"用企业微信应用新建一个群"`
	Target
	Name    string  `json:"name" v:"required|max-length:50#bot.group_name_required|bot.group_name_too_long"`
	UserIDs []int64 `json:"userIds" v:"required|min-length:2|max-length:100#bot.group_members_required|bot.group_members_required|bot.group_members_too_many"`
}

type CreateGroupRes struct {
	Group   bot.Group `json:"group"`
	Skipped int       `json:"skipped" dc:"在企业微信里找不到、没有加入的人数"`
}
