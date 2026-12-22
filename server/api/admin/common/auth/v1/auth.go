package v1

type IdentityPublicProvider struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}
