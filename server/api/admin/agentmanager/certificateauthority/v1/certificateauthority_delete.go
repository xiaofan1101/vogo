package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/certificate-authorities/delete" method:"post" tags:"Agent 管理" summary:"删除 mTLS CA"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#agent.ca_required|common.batch_limit"`
}

type DeleteRes struct{}
