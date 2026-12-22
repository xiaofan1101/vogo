package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// TestConnectionReq 用保存的配置发一条测试日志。
type TestConnectionReq struct {
	g.Meta `path:"/test" method:"post" tags:"日志外发" summary:"测试日志外发目标"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type TestConnectionRes struct{}
