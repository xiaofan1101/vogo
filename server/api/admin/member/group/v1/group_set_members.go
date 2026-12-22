package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SetMembersReq struct {
	g.Meta    `path:"/group/set-members" method:"post" tags:"会员分组" summary:"批量调整会员分组"`
	MemberIds []int64 `json:"memberIds" v:"required|max-length:100#member.member_required|common.batch_limit"`
	GroupId   int64   `json:"groupId"`
}

type SetMembersRes struct{}
