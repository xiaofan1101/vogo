package system

type FieldPermissionResource struct {
	Code        string                 `json:"code"`
	Name        string                 `json:"name"`
	Module      string                 `json:"module"`
	Permissions []string               `json:"permissions"`
	Fields      []FieldPermissionField `json:"fields"`
}

type FieldPermissionField struct {
	Sources []string `json:"sources"`

	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Sensitive    bool     `json:"sensitive"`
	DefaultMode  string   `json:"defaultMode"`
	Group        string   `json:"group"`
	AllowedModes []string `json:"allowedModes"`
	FixedReason  string   `json:"fixedReason"`
}
