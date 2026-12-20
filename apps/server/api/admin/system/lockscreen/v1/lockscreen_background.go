package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// BackgroundReq 当前用户锁屏时使用的背景
type BackgroundReq struct {
	g.Meta `path:"/background" method:"get" tags:"锁屏" summary:"获取锁屏背景"`
}

// BackgroundRes 锁屏背景；source 为 user 表示使用用户自己的设置，images 只在图库模式下有内容
type BackgroundRes struct {
	Settings
	Source string  `json:"source"`
	Images []Image `json:"images"`
}
