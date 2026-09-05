package model

// AuditInfo contains the current creator and last-modifier metadata for a mutable record.
type AuditInfo struct {
	CreatedBy     int64  `json:"created_by"`
	CreatedByName string `json:"created_by_name"`
	CreatedAt     string `json:"created_at"`
	UpdatedBy     int64  `json:"updated_by"`
	UpdatedByName string `json:"updated_by_name"`
	UpdatedAt     string `json:"updated_at"`
}
