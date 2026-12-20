package v1

type Item struct {
	Id            int64  `json:"id,string"`
	EnvironmentId int64  `json:"environmentId,string"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	DataCenter    string `json:"dataCenter"`
	Status        int    `json:"status"`
	Sort          int    `json:"sort"`
}

type Fields struct {
	EnvironmentId int64  `json:"environmentId" v:"required#config_center.environment_id_required"`
	Code          string `json:"code" v:"required|max-length:64#config_center.cluster_code_required|config_center.cluster_code_too_long"`
	Name          string `json:"name" v:"required|max-length:128#config_center.cluster_name_required|config_center.cluster_name_too_long"`
	DataCenter    string `json:"dataCenter" v:"max-length:64#config_center.data_center_too_long"`
	Status        int    `json:"status" d:"1"`
	Sort          int    `json:"sort"`
}
