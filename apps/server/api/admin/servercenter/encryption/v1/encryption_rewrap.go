package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RewrapReq 启动重新加密：把全部密文改用当前主密钥，并统计各主密钥还剩多少密文
type RewrapReq struct {
	g.Meta `path:"/encryption/rewrap" method:"post" tags:"Server中心" summary:"启动重新加密" transaction:"service"`
}

// RewrapRes 启动重新加密响应
type RewrapRes struct{}
