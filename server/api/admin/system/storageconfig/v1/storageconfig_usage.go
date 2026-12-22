package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UsageReq 各存储配置保存的文件数与大小
type UsageReq struct {
	g.Meta `path:"/usage" method:"get" tags:"存储配置" summary:"按存储配置统计文件" transaction:"service"`
}

// UsageRes 存储配置文件统计响应
type UsageRes struct {
	Items []UsageItem `json:"items"`
}
