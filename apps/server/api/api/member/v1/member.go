package v1

import "github.com/gogf/gf/v2/frame/g"

type UpdateProfileReq struct {
	g.Meta             `path:"/member/profile/update" method:"post" tags:"会员中心" summary:"更新会员资料（邮箱在账号安全里用验证码更换）"`
	Nickname           string `json:"nickname" v:"max-length:100#member.nickname_too_long"`
	RealName           string `json:"realName" v:"max-length:100#member.name_too_long"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender" v:"in:0,1,2#member.gender_value_invalid"`
	Birthday           string `json:"birthday" v:"length:0,10#member.birthday_invalid"`
}

type UpdateProfileRes struct{}

type ChangePasswordReq struct {
	g.Meta      `path:"/member/password/change" method:"post" tags:"会员中心" summary:"修改会员密码"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#member.old_password_required|member.old_password_too_long"`
	NewPassword string `json:"newPassword" v:"required|max-length:128#member.new_password_required|member.new_password_too_long"`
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
	Page     int `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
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
	Ids    []int64 `json:"ids" v:"max-length:100#member.notice_mark_limit" dc:"为空表示全部标记已读"`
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
