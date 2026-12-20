package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RollbackReq struct {
	g.Meta    `path:"/releases/rollback" method:"post" tags:"配置中心" summary:"回滚发布版本"`
	ReleaseId int64  `json:"releaseId" v:"required#config_center.release_id_required"`
	Title     string `json:"title" v:"max-length:128#config_center.release_title_too_long"`
	Comment   string `json:"comment" v:"max-length:1000#config_center.release_comment_too_long"`
}

type RollbackRes = PublishRes
