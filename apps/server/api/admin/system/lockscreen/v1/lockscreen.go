package v1

// Settings 一套锁屏背景设置。
// mode：theme 跟随主题色、color 使用 color、gallery 播放图库；playMode：fixed 固定 imageId、sequential 按顺序、random 随机。
type Settings struct {
	Mode            string `json:"mode" v:"max-length:16#lock_screen.mode_invalid"`
	Color           string `json:"color" v:"max-length:7#lock_screen.color_invalid" dc:"#RRGGBB，空表示跟随主题色"`
	PlayMode        string `json:"playMode" v:"max-length:16#lock_screen.play_mode_invalid"`
	ImageId         int64  `json:"imageId,string" dc:"固定显示的图片，0 表示未指定"`
	IntervalSeconds int    `json:"intervalSeconds" dc:"10、30、60 或 300"`
}

// Image 一张可用作锁屏背景的图片
type Image struct {
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Source    string `json:"source" dc:"tenant 本租户图片，platform 平台内置图片"`
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt" dc:"临时访问地址的失效时间（秒级时间戳）"`
}

// AutoLock 无操作自动锁屏的分钟数，0 表示不自动锁屏
type AutoLock struct {
	Minutes       int  `json:"minutes" dc:"当前生效的时间"`
	TenantMinutes int  `json:"tenantMinutes" dc:"管理员设置的时间；不为 0 时个人只能选更短的时间，不能关闭"`
	UserMinutes   *int `json:"userMinutes" dc:"个人设置的时间，空表示沿用管理员的设置"`
}
