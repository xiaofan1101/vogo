package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TestSendReq struct {
	g.Meta `path:"/test" method:"post" transaction:"service" tags:"机器人" summary:"向表单里启用的地址和群各发一条测试消息"`
	Target
}

type TestSendRes struct {
	Items []TestSendItem `json:"items"`
}

type TestSendItem struct {
	Name   string `json:"name"`
	Status string `json:"status" dc:"sent 平台已接收，failed 失败，retry 太频繁，unknown 没有收到确认"`
	Reason string `json:"reason"`
}
