package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PackageReq struct {
	g.Meta          `path:"/configurations/package" method:"post" tags:"Agent 管理" summary:"下载租户 Agent 安装包" transaction:"service"`
	Id              int64  `json:"id,string" v:"required#agent.configuration_id_required"`
	OS              string `json:"os" v:"required|in:linux,windows,darwin#agent.os_required|agent.os_unsupported"`
	Arch            string `json:"arch" v:"required|in:amd64,arm64#agent.arch_required|agent.arch_unsupported"`
	Activation      string `json:"activation" d:"pending" v:"in:pending,ticket#agent.activation_invalid"`
	ValidityMinutes int    `json:"validityMinutes" d:"30" v:"min:1|max:43200#agent.ticket_validity_too_short|agent.ticket_validity_too_long"`
}

type PackageRes struct{}
