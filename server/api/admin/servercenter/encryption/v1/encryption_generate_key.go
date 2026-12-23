package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GenerateKeyReq 生成本地主密钥
type GenerateKeyReq struct {
	g.Meta `path:"/encryption/local-key" method:"post" tags:"Server中心" summary:"生成本地主密钥" transaction:"service"`
}

// GenerateKeyRes 生成的本地主密钥已写进处理请求的 Server 节点的主密钥目录；主密钥内容不返回，
// 别的节点在「Server中心 → Server节点」同步。
type GenerateKeyRes struct {
	Fingerprint string `json:"fingerprint"`
	// FileName 是主密钥文件名：指纹加生成时间（UTC），例如 3125dc1777fc320b-20261207T002159Z.key。
	FileName string `json:"fileName"`
	// Dir 是处理本次请求的节点的本地主密钥目录（绝对路径）。
	Dir string `json:"dir"`
}
