package model

import "mime/multipart"

// 图库图片来源：本租户自建或平台内置（平台租户的图片）。
const (
	GallerySourceTenant   = "tenant"
	GallerySourcePlatform = "platform"
)

// GalleryListInput 图库列表查询；Source 为 platform 时列出平台内置图片，否则列出本租户图片。
type GalleryListInput struct {
	Source   string
	Name     string
	Status   int
	Page     int
	PageSize int
}

// GalleryItem 图库图片；Url 是临时访问地址，ExpiresAt 是它的失效时间（秒级时间戳）。
// Editable 为 false 表示平台内置图片，租户只能查看。
type GalleryItem struct {
	AuditInfo
	Id        int64
	Name      string
	Status    int
	Sort      int
	Source    string
	Editable  bool
	Url       string
	ExpiresAt int64
}

// GalleryListOutput 图库列表
type GalleryListOutput struct {
	Items       []GalleryItem
	Total       int
	TotalCapped bool
}

// GalleryCreateInput 上传一张图库图片
type GalleryCreateInput struct {
	File   *multipart.FileHeader
	Name   string
	Sort   *int
	Status int
}

// GalleryUpdateInput 修改图库图片的名称、排序和状态
type GalleryUpdateInput struct {
	Id     int64
	Name   string
	Sort   *int
	Status int
}

// LockScreenImage 锁屏可用的一张图片及其临时访问地址。
type LockScreenImage struct {
	Id        int64
	Name      string
	Source    string
	Url       string
	ExpiresAt int64
}

// LockScreenSettings 一套锁屏背景设置；ImageId 为 0 表示未指定固定图片。
type LockScreenSettings struct {
	Mode            string `json:"mode"`
	Color           string `json:"color"`
	PlayMode        string `json:"playMode"`
	ImageId         int64  `json:"imageId"`
	IntervalSeconds int    `json:"intervalSeconds"`
}

// LockScreenBackgroundOutput 当前用户锁屏时实际使用的背景；Source 为 user 表示用的是用户自己的设置。
type LockScreenBackgroundOutput struct {
	LockScreenSettings
	Source string
	Images []LockScreenImage
}

// LockScreenAutoLock 无操作自动锁屏的分钟数，0 表示不自动锁屏：Minutes 是当前用户实际生效的时间，
// UserMinutes 为 nil 表示沿用租户的时间。
type LockScreenAutoLock struct {
	Minutes       int
	TenantMinutes int
	UserMinutes   *int
}

// LockScreenPreferencesOutput 个人锁屏设置；User 为 nil 表示锁屏背景沿用租户设置。
type LockScreenPreferencesOutput struct {
	AllowUserOverride bool
	Tenant            LockScreenSettings
	User              *LockScreenSettings
	AutoLock          LockScreenAutoLock
}

// LockScreenPreferencesInput 要保存的个人锁屏设置；字段为 nil 表示该项恢复沿用租户设置。
type LockScreenPreferencesInput struct {
	Background      *LockScreenSettings
	AutoLockMinutes *int
}
