package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PackageReadinessReq struct {
	g.Meta `path:"/configurations/package-readiness" method:"get" tags:"Agent 管理" summary:"检查 Agent 安装包就绪状态" transaction:"service"`
	Id     int64 `json:"id,string" v:"required#agent.configuration_id_required"`
}

type PackageReadinessRes struct {
	Ready   bool            `json:"ready"`
	Reasons []string        `json:"reasons"`
	Version string          `json:"version,omitempty"`
	Targets []PackageTarget `json:"targets"`
}
