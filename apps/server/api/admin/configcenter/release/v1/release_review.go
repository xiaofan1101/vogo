package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type ReviewReq struct {
	g.Meta    `path:"/releases/review" method:"post" tags:"配置中心" summary:"审批发布"`
	ReleaseId int64  `json:"releaseId" v:"required#config_center.release_id_required"`
	Approve   bool   `json:"approve"`
	Comment   string `json:"comment" v:"max-length:1000#config_center.review_comment_too_long"`
}

type ReviewRes = configcenterapi.EmptyRes
