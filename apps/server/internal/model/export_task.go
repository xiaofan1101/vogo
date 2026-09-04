package model

import "io"

type ExportTaskCreateInput struct {
	ExportType          string
	Query               map[string]any
	ActorUserId         int64
	ActorSessionVersion int64
}

type ExportTaskListInput struct {
	Page       int
	PageSize   int
	ExportType string
	Status     string
}

type ExportTaskItem struct {
	Id         int64          `json:"id"`
	ExportType string         `json:"export_type"`
	Query      map[string]any `json:"query"`
	Status     string         `json:"status"`
	Progress   int            `json:"progress"`
	RowCount   int            `json:"row_count"`
	FileName   string         `json:"file_name"`
	FileSize   int64          `json:"file_size"`
	Error      string         `json:"error"`
	ExpiresAt  string         `json:"expires_at"`
	StartedAt  string         `json:"started_at"`
	FinishedAt string         `json:"finished_at"`
	CreatedBy  int64          `json:"created_by"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
}

type ExportTaskListOutput struct {
	Items []ExportTaskItem
	Total int
}

type ExportTaskDownloadOutput struct {
	FileName string
	Size     int64
	Reader   io.ReadCloser
}
