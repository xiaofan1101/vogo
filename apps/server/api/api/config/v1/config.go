package v1

import "github.com/gogf/gf/v2/frame/g"

type ConfigReq struct {
	g.Meta     `path:"/configs/{appId}/{cluster}/{namespace}" method:"get" tags:"配置中心客户端" summary:"读取发布配置"`
	AppId      string `json:"appId" in:"path"`
	Cluster    string `json:"cluster" in:"path"`
	Namespace  string `json:"namespace" in:"path"`
	DataCenter string `json:"dataCenter"`
	Labels     string `json:"labels"`
	ReleaseKey string `json:"releaseKey"`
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
	Format     string `json:"format" in:"path"`
	AppId      string `json:"appId" in:"path"`
	Cluster    string `json:"cluster" in:"path"`
	Namespace  string `json:"namespace" in:"path"`
	DataCenter string `json:"dataCenter"`
	Labels     string `json:"labels"`
	ReleaseKey string `json:"releaseKey"`
}

type RawConfigRes struct{}

type NotificationsReq struct {
	g.Meta        `path:"/notifications/v2" method:"get" tags:"配置中心客户端" summary:"长轮询配置变更"`
	AppId         string `json:"appId" v:"required#appId 不能为空"`
	Cluster       string `json:"cluster" d:"default"`
	DataCenter    string `json:"dataCenter"`
	Notifications string `json:"notifications" v:"required#notifications 不能为空"`
}

type ClientNotification struct {
	NamespaceName  string `json:"namespaceName"`
	NotificationId int64  `json:"notificationId"`
}

type NotificationsRes []ClientNotification
