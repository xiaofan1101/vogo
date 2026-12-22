package v1

type Option struct {
	Id        int64  `json:"id,string"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}
