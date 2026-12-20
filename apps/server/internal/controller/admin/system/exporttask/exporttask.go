package exporttask

import (
	exporttaskv1 "vogo/api/admin/system/exporttask/v1"
	"vogo/internal/model"
)

func mapExportTaskItem(item model.ExportTaskItem) exporttaskv1.Item {
	return exporttaskv1.Item{Id: item.Id, ExportType: item.ExportType, Query: item.Query, Status: item.Status,
		Progress: item.Progress, RowCount: item.RowCount, FileName: item.FileName, FileSize: item.FileSize,
		Error: item.Error, ExpiresAt: item.ExpiresAt, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt,
		CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt}
}
