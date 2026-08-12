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

type PageReq struct {
	Page     int `json:"page" d:"1" v:"min:1"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:200"`
}
