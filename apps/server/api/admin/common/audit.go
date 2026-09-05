package common

// AuditInfo contains user-facing audit metadata for mutable records.
type AuditInfo struct {
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	UpdatedBy     int64  `json:"updatedBy,string"`
	UpdatedByName string `json:"updatedByName"`
	UpdatedAt     string `json:"updatedAt"`
}
