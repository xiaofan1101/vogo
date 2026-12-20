package v1

import (
	systemapi "vogo/api/admin/system"
)

// Item 图库图片；url 是临时访问地址，expiresAt 是它的失效时间（秒级时间戳）
type Item struct {
	systemapi.AuditInfo
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Source    string `json:"source" dc:"tenant 本租户图片，platform 平台内置图片"`
	Editable  bool   `json:"editable" dc:"false 表示平台内置图片，当前租户只能查看"`
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}
