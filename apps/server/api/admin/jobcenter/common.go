package jobcenter

const (
	JobStatusDisabled = "disabled"
	JobStatusEnabled  = "enabled"

	MisfirePolicyIgnore   = "ignore"
	MisfirePolicyFireOnce = "fire_once"
	MisfirePolicyCatchUp  = "catch_up"
)

type EmptyRes struct{}

type IdRes struct {
	Id int64 `json:"id,string"`
}

type PageParams struct {
	Page     int `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
}
