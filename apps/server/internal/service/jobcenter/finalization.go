package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
)

func fixedDelayNextAfterTerminal(snapshot *gjson.Json, triggerType, status string, finishedAt time.Time) (*time.Time, error) {
	if triggerType != jobmodel.ScheduleTypeFixedDelay || !isExecutionTerminalStatus(status) ||
		snapshotString(snapshot, "scheduleType", jobmodel.ScheduleTypeNone) != jobmodel.ScheduleTypeFixedDelay {
		return nil, nil
	}
	intervalSeconds := snapshotInt(snapshot, "intervalSeconds", 0)
	if intervalSeconds <= 0 {
		return nil, nil
	}
	next, err := NextAfterCompletion(ScheduleSpec{Type: jobmodel.ScheduleTypeFixedDelay, IntervalSeconds: int64(intervalSeconds)}, finishedAt)
	if err != nil {
		return nil, err
	}
	return &next, nil
}

func isExecutionTerminalStatus(status string) bool {
	return status == jobmodel.ExecutionStatusSucceeded || status == jobmodel.ExecutionStatusFailed ||
		status == jobmodel.ExecutionStatusTimedOut || status == jobmodel.ExecutionStatusCancelled ||
		status == jobmodel.ExecutionStatusSkipped
}

func (s *Service) finalizeTerminalExecution(
	ctx context.Context,
	tx gdb.TX,
	tenantID string,
	executionID int64,
	errorMessage string,
	finishedAt time.Time,
) (string, bool, error) {
	status, firstTerminal, err := aggregateExecution(ctx, tx, tenantID, executionID, finishedAt)
	if err != nil || !firstTerminal {
		return status, firstTerminal, err
	}

	var execution entity.JobExecution
	if err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: executionID, TenantId: tenantID}).Where("deleted_at IS NULL").Scan(&execution); err != nil {
		return "", false, err
	}
	if errorMessage != "" {
		if _, err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: executionID, TenantId: tenantID}).
			Data(do.JobExecution{ErrorMessage: errorMessage}).Update(); err != nil {
			return "", false, err
		}
	}
	next, err := fixedDelayNextAfterTerminal(execution.DefinitionSnapshot, execution.TriggerType, status, finishedAt)
	if err != nil {
		return "", false, err
	}
	if next != nil {
		if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(ctx).
			Where(do.JobDefinition{Id: execution.JobId, TenantId: tenantID, Status: jobmodel.StatusEnabled}).
			Where("deleted_at IS NULL AND next_trigger_at IS NULL").
			Data(do.JobDefinition{NextTriggerAt: gtime.New(*next)}).Update(); err != nil {
			return "", false, err
		}
	}
	if err = createAlertEvents(ctx, tx, tenantID, execution.JobId, execution.Id, status, errorMessage, finishedAt); err != nil {
		return "", false, err
	}
	if err = s.triggerDependentJobs(ctx, tx, tenantID, execution.JobId, execution.Id, status); err != nil {
		return "", false, err
	}
	return status, true, nil
}
