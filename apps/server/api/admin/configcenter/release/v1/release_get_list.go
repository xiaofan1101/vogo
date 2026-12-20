package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/releases" method:"get" tags:"配置中心" summary:"发布记录列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	AppId         int64  `json:"appId"`
	EnvironmentId int64  `json:"environmentId"`
	NamespaceId   int64  `json:"namespaceId"`
	Status        string `json:"status" v:"max-length:16#config_center.release_status_invalid"`
	ReleaseType   string `json:"releaseType" v:"max-length:16#config_center.release_type_invalid"`
}

type GetListRes struct {
	Items                []Item `json:"items"`
	Total                int    `json:"total"`
	RetainedPerNamespace int    `json:"retainedPerNamespace" dc:"每个命名空间保留的已发布记录条数，更早的自动清理后不能再回滚"`
}
