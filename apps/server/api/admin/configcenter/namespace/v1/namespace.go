package v1

type Item struct {
	Id                   int64  `json:"id,string"`
	AppId                int64  `json:"appId,string"`
	ClusterId            int64  `json:"clusterId,string"`
	Name                 string `json:"name"`
	Format               string `json:"format"`
	IsPublic             bool   `json:"isPublic"`
	CurrentReleaseId     int64  `json:"currentReleaseId,string"`
	CurrentGrayReleaseId int64  `json:"currentGrayReleaseId,string"`
	DraftVersion         int64  `json:"draftVersion"`
	PublishedVersion     int64  `json:"publishedVersion"`
	HasDraftChanges      bool   `json:"hasDraftChanges"`
	Status               int    `json:"status"`
	Remark               string `json:"remark"`
	UpdatedAt            string `json:"updatedAt"`
}

type Fields struct {
	ClusterId int64  `json:"clusterId" v:"required#config_center.cluster_id_required"`
	Name      string `json:"name" v:"required|max-length:128#config_center.namespace_name_required|config_center.namespace_name_too_long"`
	Format    string `json:"format" d:"properties" v:"max-length:16#config_center.namespace_format_invalid"`
	IsPublic  bool   `json:"isPublic"`
	Status    int    `json:"status" d:"1"`
	Remark    string `json:"remark" v:"max-length:500#config_center.namespace_remark_too_long"`
}
