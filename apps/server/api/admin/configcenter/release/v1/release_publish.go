package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PublishReq struct {
	g.Meta               `path:"/releases/publish" method:"post" tags:"配置中心" summary:"提交发布"`
	NamespaceId          int64    `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	ExpectedDraftVersion int64    `json:"expectedDraftVersion"`
	Title                string   `json:"title" v:"required|max-length:128#config_center.release_title_required|config_center.release_title_too_long"`
	Comment              string   `json:"comment" v:"max-length:1000#config_center.release_comment_too_long"`
	ReleaseType          string   `json:"releaseType" d:"normal" v:"max-length:16#config_center.release_type_unsupported"`
	GrayRule             GrayRule `json:"grayRule"`
}

type PublishRes struct {
	Id     int64  `json:"id,string"`
	Status string `json:"status"`
}
