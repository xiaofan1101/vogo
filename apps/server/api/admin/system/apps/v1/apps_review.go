package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ReviewReq struct {
	g.Meta       `path:"/apps/review" method:"post" tags:"API 管理" summary:"审批开发者的应用申请或授权申请"`
	Id           int64  `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	Approve      bool   `json:"approve"`
	ReviewRemark string `json:"reviewRemark" v:"max-length:500#openapi.app_text_too_long"`
	GrantInput
}

type ReviewRes struct{}
