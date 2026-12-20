package model

// DeletedDataListInput identifies a registered business resource, never a table
// or schema supplied by the client.
type DeletedDataListInput struct {
	TargetTenantId string
	Resource       string
	Keyword        string
	Page           int
	PageSize       int
}

type DeletedDataItem struct {
	Id                   string            `json:"id"`
	Values               map[string]string `json:"values"`
	DeletedAt            string            `json:"deletedAt"`
	DeletedBy            string            `json:"deletedBy"`
	RestoreBlockedReason string            `json:"restoreBlockedReason"`
	PurgeBlockedReason   string            `json:"purgeBlockedReason"`
}

type DeletedDataListOutput struct {
	Items    []DeletedDataItem `json:"items"`
	Total    int               `json:"total"`
	ViewMode string            `json:"viewMode"`
}

type DeletedDataMutationInput struct {
	TargetTenantId string
	Resource       string
	Ids            []int64
	Keys           []string // Wire IDs; public resources use stable string identities.
}

type DeletedDataPreviewOutput struct {
	Deferred     bool `json:"deferred"`
	Records      int  `json:"records"`
	RelatedCount int  `json:"relatedCount"`
}
