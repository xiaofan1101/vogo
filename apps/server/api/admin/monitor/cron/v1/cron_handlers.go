package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// HandlersReq 可以作为调用目标的已注册处理器
type HandlersReq struct {
	g.Meta `path:"/handlers" method:"get" tags:"定时任务管理" summary:"获取可选的调用目标"`
}

// HandlersRes 已注册处理器名称
type HandlersRes struct {
	Items []string `json:"items"`
}
