package v1

type Delegation struct {
	DelegateID int64  `json:"delegateId,string"`
	StartsAt   string `json:"startsAt" v:"max-length:40#flow.delegation_start_invalid"`
	EndsAt     string `json:"endsAt" v:"max-length:40#flow.delegation_end_invalid"`
	Enabled    bool   `json:"enabled"`
	Revision   int    `json:"revision"`
}
