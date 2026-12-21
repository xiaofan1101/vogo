package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ConfigReq struct {
	g.Meta     `path:"/configs/{appId}/{cluster}/{namespace}" method:"get" tags:"配置中心客户端" summary:"读取发布配置" auth:"bearer"`
	AppId      string `json:"appId" in:"path" v:"max-length:64#config_center.client_app_id_too_long"`
	Cluster    string `json:"cluster" in:"path" v:"max-length:64#config_center.client_cluster_too_long"`
	Namespace  string `json:"namespace" in:"path" v:"max-length:128#config_center.client_namespace_too_long"`
	DataCenter string `json:"dataCenter" v:"max-length:64#config_center.client_data_center_too_long"`
	Labels     string `json:"labels" v:"max-length:8192#config_center.client_labels_too_long" dc:"JSON 对象，最多 20 个键，键不超过 64 个字符，值不超过 256 个字符"`
	ReleaseKey string `json:"releaseKey" v:"max-length:64#config_center.client_release_key_too_long"`
}

type ConfigRes struct {
	AppId          string            `json:"appId"`
	Cluster        string            `json:"cluster"`
	NamespaceName  string            `json:"namespaceName"`
	ReleaseKey     string            `json:"releaseKey"`
	Configurations map[string]string `json:"configurations"`
}
