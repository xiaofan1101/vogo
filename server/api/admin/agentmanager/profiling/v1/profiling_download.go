package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	commonapi "vogo/api/admin/common"
)

// DownloadReq 下载一次采集的 zip（每种剖析一个 <类型>.pb.gz，go tool pprof 可直接打开）。
type DownloadReq struct {
	g.Meta `path:"/profiling/download" method:"get" tags:"Agent 管理" summary:"下载性能剖析"`
	Id     string `json:"id" v:"required|max-length:20|regex:^[0-9]{1,20}$#diagnostics.not_found|diagnostics.not_found|diagnostics.not_found"`
}

type DownloadRes = commonapi.ProfilingDownloadRes
