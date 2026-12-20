package v1

type FieldAccessRoute struct {
	Resource string            `json:"resource"`
	Inputs   map[string]string `json:"inputs"`
	Queries  map[string]string `json:"queries"`
}
