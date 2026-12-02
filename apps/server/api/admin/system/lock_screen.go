package system

import "github.com/gogf/gf/v2/frame/g"

// LockScreenSettings 一套锁屏背景设置。
// mode：theme 跟随主题色、color 使用 color、gallery 播放图库；playMode：fixed 固定 imageId、sequential 按顺序、random 随机。
type LockScreenSettings struct {
	Mode            string `json:"mode" v:"max-length:16"`
	Color           string `json:"color" v:"max-length:7" dc:"#RRGGBB，空表示跟随主题色"`
	PlayMode        string `json:"playMode" v:"max-length:16"`
	ImageId         int64  `json:"imageId,string" dc:"固定显示的图片，0 表示未指定"`
	IntervalSeconds int    `json:"intervalSeconds" dc:"10、30、60 或 300"`
}

// LockScreenImage 一张可用作锁屏背景的图片
type LockScreenImage struct {
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Source    string `json:"source" dc:"tenant 本租户图片，platform 平台内置图片"`
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt" dc:"临时访问地址的失效时间（秒级时间戳）"`
}

// LockScreenBackgroundReq 当前用户锁屏时使用的背景
type LockScreenBackgroundReq struct {
	g.Meta `path:"/background" method:"get" tags:"锁屏" summary:"获取锁屏背景"`
}

// LockScreenBackgroundRes 锁屏背景；source 为 user 表示使用用户自己的设置，images 只在图库模式下有内容
type LockScreenBackgroundRes struct {
	LockScreenSettings
	Source string            `json:"source"`
	Images []LockScreenImage `json:"images"`
}

// LockScreenImagesReq 当前用户可选作锁屏背景的图片
type LockScreenImagesReq struct {
	g.Meta `path:"/images" method:"get" tags:"锁屏" summary:"获取可选的锁屏图片"`
}

// LockScreenImagesRes 可选的锁屏图片
type LockScreenImagesRes struct {
	Items []LockScreenImage `json:"items"`
}

// LockScreenPreferencesReq 个人锁屏设置
type LockScreenPreferencesReq struct {
	g.Meta `path:"/preferences" method:"get" tags:"锁屏" summary:"获取个人锁屏设置"`
}

// LockScreenPreferencesRes 个人锁屏设置；user 为空表示沿用租户设置
type LockScreenPreferencesRes struct {
	AllowUserOverride bool                `json:"allowUserOverride"`
	Tenant            LockScreenSettings  `json:"tenant"`
	User              *LockScreenSettings `json:"user"`
}

// LockScreenPreferencesSaveReq 保存个人锁屏设置；settings 为空表示恢复沿用租户设置
type LockScreenPreferencesSaveReq struct {
	g.Meta   `path:"/preferences" method:"post" tags:"锁屏" summary:"保存个人锁屏设置"`
	Settings *LockScreenSettings `json:"settings"`
}

// LockScreenPreferencesSaveRes 保存个人锁屏设置响应
type LockScreenPreferencesSaveRes struct{}
