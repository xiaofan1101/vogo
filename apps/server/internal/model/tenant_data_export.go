package model

type TenantDataExportListInput struct {
	Page     int
	PageSize int
}

type TenantDataExportListOutput struct {
	Items         []TenantDataExportItem
	Total         int
	RetentionDays int
	HasUnfinished bool
}

type TenantDataExportItem struct {
	Id            string `json:"id"`
	Status        string `json:"status"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	CreatedBy     int64  `json:"created_by"`
	CreatedByName string `json:"created_by_name"`
	CreatedAt     string `json:"created_at"`
	FinishedAt    string `json:"finished_at"`
	ExpiresAt     string `json:"expires_at"`
	Downloadable  bool   `json:"downloadable"`
}

type TenantDataExportCreateOutput struct {
	Id     string
	Status string
}
