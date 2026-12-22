package v1

type Option struct {
	ID       int64  `json:"id,string"`
	Name     string `json:"name"`
	Inactive bool   `json:"inactive" dc:"已停用或不在有效期内，只在按 ids 回显时出现"`
}
