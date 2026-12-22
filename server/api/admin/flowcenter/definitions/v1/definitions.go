package v1

import (
	flowcenterapi "vogo/api/admin/flowcenter"
)

type Definition struct {
	ID                 int64                `json:"id,string"`
	Code               string               `json:"code"`
	Name               string               `json:"name"`
	Category           string               `json:"category"`
	Description        string               `json:"description"`
	Enabled            bool                 `json:"enabled"`
	Revision           int                  `json:"revision"`
	PublishedVersionID int64                `json:"publishedVersionId,string"`
	UnpublishedChanges bool                 `json:"unpublishedChanges" dc:"发布过，但草稿、名称或分类和正在使用的发布版不同"`
	UpdatedAt          string               `json:"updatedAt"`
	Config             flowcenterapi.Config `json:"config"`
	RoleIDs            []string             `json:"roleIds"`
}

type Fields struct {
	Revision    int                  `json:"revision"`
	Code        string               `json:"code" v:"max-length:80#flow.code_too_long"`
	Name        string               `json:"name" v:"max-length:128#flow.name_too_long"`
	Category    string               `json:"category" v:"max-length:80#flow.category_too_long"`
	Description string               `json:"description" v:"max-length:1000#flow.description_too_long"`
	Enabled     bool                 `json:"enabled"`
	Config      flowcenterapi.Config `json:"config"`
	RoleIDs     []string             `json:"roleIds" v:"max-length:100|foreach|length:0,20#flow.start_roles_too_many||flow.role_id_invalid"`
}
