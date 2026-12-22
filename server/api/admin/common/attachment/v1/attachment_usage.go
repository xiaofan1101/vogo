package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UsageReq 当前租户附件用量请求
type UsageReq struct {
	g.Meta `path:"/usage" method:"get" tags:"文件管理" summary:"获取附件用量与存储配额"`
}

// UsageRes 当前租户附件用量，quotaMb 为 0 表示不限
type UsageRes struct {
	FileCount int64 `json:"fileCount"`
	TotalSize int64 `json:"totalSize"`
	QuotaMb   int64 `json:"quotaMb"`
	// MaxSizeMb、AllowedExt 是当前生效的上传限制，AllowedExt 为空表示不限后缀。
	MaxSizeMb  int64    `json:"maxSizeMb"`
	AllowedExt []string `json:"allowedExt"`
}
