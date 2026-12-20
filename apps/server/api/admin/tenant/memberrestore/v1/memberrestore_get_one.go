package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetOneReq 会员资料恢复任务详情请求
type GetOneReq struct {
	g.Meta `path:"/member-restore/detail" method:"get" tags:"租户备份" summary:"获取会员资料恢复任务详情"`
	Id     string `json:"id" v:"required|max-length:32#backup.member_restore_id_required|backup.member_restore_id_too_long"`
}

// GetOneRes 会员资料恢复任务详情响应：进度、指定的会员和跳过明细（最多前 1000 条）。
type GetOneRes struct {
	Item
	MemberIds []string `json:"memberIds"`
	Skips     []Skip   `json:"skips"`
}
