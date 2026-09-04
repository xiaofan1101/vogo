package content

import (
	"github.com/gogf/gf/v2/frame/g"

	tenantv1 "vogo/api/admin/tenant"
)

type PortalSiteConfigReq struct {
	g.Meta   `path:"/site/config" method:"get" tags:"官网" summary:"获取官网站点配置"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

type PortalSiteConfigRes = tenantv1.TenantPublicConfigRes

type PortalHomeReq struct {
	g.Meta   `path:"/cms/home" method:"get" tags:"官网" summary:"获取官网首页内容"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

type PortalHomeRes struct {
	Site     tenantv1.TenantPublicConfigRes `json:"site"`
	Page     CmsPageItem                    `json:"page"`
	Blocks   []CmsBlockItem                 `json:"blocks"`
	Articles []CmsArticleItem               `json:"articles"`
}

type PortalArticleListReq struct {
	g.Meta   `path:"/cms/articles" method:"get" tags:"官网" summary:"获取官网文章列表"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:50"`
	Type     string `json:"type"`
	Keyword  string `json:"keyword"`
}

type PortalArticleListRes struct {
	Items []CmsArticleItem `json:"items"`
	Total int              `json:"total"`
}

type PortalArticleDetailReq struct {
	g.Meta   `path:"/cms/article/detail" method:"get" tags:"官网" summary:"获取官网文章详情"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
	Id       int64  `json:"id"`
	Slug     string `json:"slug"`
}

type PortalArticleDetailRes struct {
	Item CmsArticleItem `json:"item"`
}

type PortalMemberRegisterReq struct {
	g.Meta   `path:"/member/register" method:"post" tags:"官网会员" summary:"官网会员注册"`
	TenantId string `json:"tenantId"`
	Username string `json:"username" v:"required#账号不能为空"`
	Password string `json:"password" v:"required#密码不能为空"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	RealName string `json:"realName"`
	Birthday string `json:"birthday"`
}

type PortalMemberRegisterRes struct{}

type PortalMemberLoginReq struct {
	g.Meta   `path:"/member/login" method:"post" tags:"官网会员" summary:"官网会员登录"`
	TenantId string `json:"tenantId"`
	Username string `json:"username" v:"required#账号不能为空"`
	Password string `json:"password" v:"required#密码不能为空"`
}

type PortalMemberLoginRes struct {
	AccessToken string `json:"accessToken"`
	TenantId    string `json:"tenantId"`
	MemberId    int64  `json:"memberId,string"`
	UserId      string `json:"userId"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
}

type PortalMemberProfileReq struct {
	g.Meta `path:"/member/profile" method:"get" tags:"官网会员" summary:"获取官网会员资料"`
}

type PortalMemberProfileRes struct {
	Id                 int64  `json:"id,string"`
	TenantId           string `json:"tenantId"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"realName"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId,string"`
	AvatarUrl          string `json:"avatarUrl"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"levelId,string"`
	GroupId            int64  `json:"groupId,string"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"registerAt"`
	RegisterIp         string `json:"registerIp"`
}
