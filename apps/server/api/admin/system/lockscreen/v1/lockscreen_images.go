package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ImagesReq 当前用户可选作锁屏背景的图片
type ImagesReq struct {
	g.Meta `path:"/images" method:"get" tags:"锁屏" summary:"获取可选的锁屏图片"`
}

// ImagesRes 可选的锁屏图片
type ImagesRes struct {
	Items []Image `json:"items"`
}
