package v1

import "github.com/gogf/gf/v2/frame/g"

type ConfigReq struct {
	g.Meta     `path:"/configs/{appId}/{cluster}/{namespace}" method:"get" tags:"配置中心客户端" summary:"读取发布配置"`
	AppId      string `json:"appId" in:"path" v:"max-length:64#appId 不能超过64个字符"`
	Cluster    string `json:"cluster" in:"path" v:"max-length:64#cluster 不能超过64个字符"`
	Namespace  string `json:"namespace" in:"path" v:"max-length:128#namespace 不能超过128个字符"`
	DataCenter string `json:"dataCenter" v:"max-length:64#dataCenter 不能超过64个字符"`
	Labels     string `json:"labels" v:"max-length:8192#labels 不能超过8192个字符" dc:"JSON 对象，最多 20 个键，键不超过 64 个字符，值不超过 256 个字符"`
	ReleaseKey string `json:"releaseKey" v:"max-length:64#releaseKey 不能超过64个字符"`
}

type ConfigRes struct {
	AppId          string            `json:"appId"`
	Cluster        string            `json:"cluster"`
	NamespaceName  string            `json:"namespaceName"`
	ReleaseKey     string            `json:"releaseKey"`
	Configurations map[string]string `json:"configurations"`
}

type RawConfigReq struct {
	g.Meta     `path:"/configfiles/{format}/{appId}/{cluster}/{namespace}" method:"get" tags:"配置中心客户端" summary:"读取原始格式配置"`
	Format     string `json:"format" in:"path" v:"max-length:16#format 不受支持"`
	AppId      string `json:"appId" in:"path" v:"max-length:64#appId 不能超过64个字符"`
	Cluster    string `json:"cluster" in:"path" v:"max-length:64#cluster 不能超过64个字符"`
	Namespace  string `json:"namespace" in:"path" v:"max-length:128#namespace 不能超过128个字符"`
	DataCenter string `json:"dataCenter" v:"max-length:64#dataCenter 不能超过64个字符"`
	Labels     string `json:"labels" v:"max-length:8192#labels 不能超过8192个字符" dc:"JSON 对象，最多 20 个键，键不超过 64 个字符，值不超过 256 个字符"`
	ReleaseKey string `json:"releaseKey" v:"max-length:64#releaseKey 不能超过64个字符"`
}

type RawConfigRes struct{}

type NotificationsReq struct {
	g.Meta        `path:"/notifications/v2" method:"get" tags:"配置中心客户端" summary:"长轮询配置变更"`
	AppId         string `json:"appId" v:"required|max-length:64#appId 不能为空|appId 不能超过64个字符"`
	Cluster       string `json:"cluster" d:"default" v:"max-length:64#cluster 不能超过64个字符"`
	DataCenter    string `json:"dataCenter" v:"max-length:64#dataCenter 不能超过64个字符"`
	Notifications string `json:"notifications" v:"required|max-length:32768#notifications 不能为空|notifications 不能超过32768个字符" dc:"JSON 数组，最多订阅 100 个命名空间"`
}

type ClientNotification struct {
	NamespaceName  string `json:"namespaceName"`
	NotificationId int64  `json:"notificationId"`
}

type NotificationsRes []ClientNotification
