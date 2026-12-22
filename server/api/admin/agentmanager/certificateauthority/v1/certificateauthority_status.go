package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta  `path:"/certificate-authorities/status" method:"post" tags:"Agent 管理" summary:"启停 mTLS CA"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#agent.ca_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type StatusRes struct{}
