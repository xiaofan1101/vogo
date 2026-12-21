package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type NotificationsReq struct {
	g.Meta        `path:"/notifications/v2" method:"get" tags:"配置中心客户端" summary:"长轮询配置变更" auth:"bearer"`
	AppId         string `json:"appId" v:"required|max-length:64#config_center.client_app_id_required|config_center.client_app_id_too_long"`
	Cluster       string `json:"cluster" d:"default" v:"max-length:64#config_center.client_cluster_too_long"`
	DataCenter    string `json:"dataCenter" v:"max-length:64#config_center.client_data_center_too_long"`
	Notifications string `json:"notifications" v:"required|max-length:32768#config_center.client_notifications_required|config_center.client_notifications_too_long" dc:"JSON 数组，最多订阅 100 个命名空间"`
}

type NotificationsRes []ClientNotification
