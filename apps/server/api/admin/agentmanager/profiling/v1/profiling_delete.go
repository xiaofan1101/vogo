package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// DeleteReq 删除采集；等待中的采集一并撤回。
type DeleteReq struct {
	g.Meta `path:"/profiling/delete" method:"post" tags:"Agent 管理" summary:"删除性能剖析"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|max-length:20#diagnostics.ids_required|diagnostics.ids_required||diagnostics.not_found" dc:"编号格式由服务层校验"`
}

type DeleteRes = commonapi.ProfilingDeleteRes
