package system

import "github.com/gogf/gf/v2/frame/g"

type AccountLockListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"账号锁定" summary:"获取账号锁定列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Username string `json:"username"`
	Status   int    `json:"status"`
}

type AccountLockListRes struct {
	Items []AccountLockItem `json:"items"`
	Total int               `json:"total"`
}

type AccountLockItem struct {
	Id        int64  `json:"id,string"`
	Username  string `json:"username"`
	UserId    int64  `json:"userId,string"`
	Reason    string `json:"reason"`
	ExpiresAt string `json:"expiresAt"`
	Status    int    `json:"status"`
	CreatedAt string `json:"createdAt"`
}

type AccountLockUnlockReq struct {
	g.Meta `path:"/unlock" method:"post" tags:"账号锁定" summary:"解除账号锁定"`
	Id     int64 `json:"id" v:"required#锁定记录ID不能为空"`
}

type AccountLockUnlockRes struct{}
