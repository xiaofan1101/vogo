package v1

import "github.com/gogf/gf/v2/frame/g"

type UpdateProfileReq struct {
	g.Meta             `path:"/member/profile/update" method:"post" tags:"会员中心" summary:"更新会员资料"`
	Phone              string `json:"phone" v:"max-length:32#手机号不能超过32个字符"`
	Email              string `json:"email" v:"max-length:160#邮箱不能超过160个字符"`
	Nickname           string `json:"nickname" v:"max-length:100"`
	RealName           string `json:"realName" v:"max-length:100"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender" v:"in:0,1,2"`
	Birthday           string `json:"birthday" v:"length:0,10"`
}

type UpdateProfileRes struct{}

type ChangePasswordReq struct {
	g.Meta      `path:"/member/password/change" method:"post" tags:"会员中心" summary:"修改会员密码"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#原密码不能为空|原密码不能超过128个字符"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#新密码不能为空|新密码不能超过128个字符"`
}

type ChangePasswordRes struct{}

type CheckinReq struct {
	g.Meta `path:"/member/checkin" method:"post" tags:"会员中心" summary:"会员签到"`
}

type CheckinRes struct {
	CheckedIn    bool   `json:"checkedIn"`
	CheckinDate  string `json:"checkinDate"`
	RewardPoints int64  `json:"rewardPoints"`
	Points       int64  `json:"points"`
}

type CheckinStatusReq struct {
	g.Meta `path:"/member/checkin/status" method:"get" tags:"会员中心" summary:"获取签到状态"`
}

type CheckinStatusRes = CheckinRes

type PageReq struct {
	Page     int `json:"page" d:"1" v:"min:1"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:100"`
}

type PointsLogsReq struct {
	g.Meta `path:"/member/points/logs" method:"get" tags:"会员中心" summary:"获取积分流水"`
	PageReq
}

type PointsLogsRes struct {
	Items []PointsLogItem `json:"items"`
	Total int             `json:"total"`
}

type PointsLogItem struct {
	Id         int64  `json:"id,string"`
	ChangeType string `json:"changeType"`
	Points     int64  `json:"points"`
	Balance    int64  `json:"balance"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"createdAt"`
}

type BalanceLogsReq struct {
	g.Meta `path:"/member/balance/logs" method:"get" tags:"会员中心" summary:"获取资金流水"`
	PageReq
}

type BalanceLogsRes struct {
	Balance int64            `json:"balance"`
	Items   []BalanceLogItem `json:"items"`
	Total   int              `json:"total"`
}

type BalanceLogItem struct {
	Id            int64  `json:"id,string"`
	ChangeType    string `json:"changeType"`
	Amount        int64  `json:"amount"`
	BeforeBalance int64  `json:"beforeBalance"`
	AfterBalance  int64  `json:"afterBalance"`
	BizNo         string `json:"bizNo"`
	Reason        string `json:"reason"`
	CreatedAt     string `json:"createdAt"`
}

type NoticesReq struct {
	g.Meta `path:"/member/notices" method:"get" tags:"会员中心" summary:"获取会员通知"`
	PageReq
}

type NoticesRes struct {
	Items []NoticeItem `json:"items"`
	Total int          `json:"total"`
}

type NoticeItem struct {
	Id          int64  `json:"id,string"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	IsRead      bool   `json:"isRead"`
	ReadAt      string `json:"readAt"`
	PublishedAt string `json:"publishedAt"`
}

type NoticeReadReq struct {
	g.Meta `path:"/member/notices/read" method:"post" tags:"会员中心" summary:"标记会员通知已读"`
	Ids    []int64 `json:"ids" v:"max-length:100#单次最多标记100条通知" dc:"为空表示全部标记已读"`
}

type NoticeReadRes struct{}

type MenusReq struct {
	g.Meta `path:"/member/menus" method:"get" tags:"会员中心" summary:"获取会员菜单"`
}

type MenusRes struct {
	Items []MenuItem `json:"items"`
}

type MenuItem struct {
	Id       int64  `json:"id,string"`
	Pid      int64  `json:"pid,string"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Icon     string `json:"icon"`
	MenuType string `json:"menuType"`
	External bool   `json:"external"`
	Sort     int    `json:"sort"`
}
