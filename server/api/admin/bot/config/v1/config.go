package v1

import (
	"vogo/api/admin/bot"
)

// Target 指明表单属于哪个模块的哪条配置：按模块检查权限，并把留空的密钥补成已保存的值。
type Target struct {
	Owner    string         `json:"owner" v:"required|max-length:32#bot.owner_unknown|bot.owner_unknown" dc:"配置归属的模块，如 notification、alert、flow"`
	ConfigID int64          `json:"configId" v:"min:0#bot.owner_unknown" dc:"正在编辑的配置编号，新增时为 0"`
	Config   bot.ConfigForm `json:"config" dc:"表单当前填写的内容"`
}
