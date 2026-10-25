package queueops

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/safelog"
	jobService "vogo/internal/service/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/internal/service/system/exporttask"
	"vogo/internal/tenancy"
)

const (
	QueueJobExecution    = "job_execution"
	QueueJobAlert        = "job_alert_event"
	QueueAttachment      = "attachment_delete"
	QueueExport          = "export_task"
	QueueMonitorDelivery = "monitor_alert_delivery"
)

var queueNames = map[string]string{
	QueueJobExecution:    "任务执行",
	QueueJobAlert:        "任务告警投递",
	QueueAttachment:      "附件删除",
	QueueExport:          "异步导出",
	QueueMonitorDelivery: "系统告警投递",
}

var queueURLPattern = regexp.MustCompile(`https?://[^\s]+`)

// jobQueueAccessCodes 让任务中心的队列沿用任务中心自己的权限码，业务队列权限不能替代。
var jobQueueAccessCodes = map[string]map[string]string{
	QueueJobExecution: {"list": "job-center:execution:list", "retry": "job-center:execution:retry", "cancel": "job-center:execution:cancel"},
	QueueJobAlert:     {"list": "job-center:alert:list", "retry": "job-center:alert:manage", "cancel": "job-center:alert:manage"},
}

// hasAccessCode 查询当前用户是否拥有权限码；测试可替换。
var hasAccessCode = func(ctx context.Context, userId int64, codes []string) (bool, error) {
	return systemservice.Menu().HasAnyAccessCode(ctx, userId, codes)
}

// ensureQueueAccess 校验任务中心队列的操作权限；其余队列只受业务队列权限控制。
func ensureQueueAccess(ctx context.Context, queue, action string) error {
	codes, ok := jobQueueAccessCodes[queue]
	if !ok {
		return nil
	}
	allowed, err := hasAccessCode(ctx, bizctx.UserID(ctx), []string{codes[action]})
	if err != nil {
		return err
	}
	if !allowed {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "没有任务中心的对应权限")
	}
	return nil
}

type Service struct{}

var service = &Service{}

func QueueOps() *Service {
	return service
}

func inputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

// visibleQueues 返回当前用户能查看的队列；没有任务中心查看权限时隐藏对应队列。
func (s *Service) visibleQueues(ctx context.Context) ([]string, error) {
	queues := make([]string, 0, len(queueNames))
	for _, queue := range []string{QueueJobExecution, QueueJobAlert, QueueAttachment, QueueExport, QueueMonitorDelivery} {
		if err := ensureQueueAccess(ctx, queue, "list"); err != nil {
			if gerror.Code(err).Code() == consts.CodeNoPermission {
				continue
			}
			return nil, err
		}
		queues = append(queues, queue)
	}
	return queues, nil
}

func (s *Service) Overview(ctx context.Context) (*model.QueueOverviewOutput, error) {
	queues, err := s.visibleQueues(ctx)
	if err != nil {
		return nil, err
	}
	output := &model.QueueOverviewOutput{Items: make([]model.QueueOverviewItem, 0, len(queues))}
	for _, queue := range queues {
		stats, err := s.queueStats(ctx, queue)
		if err != nil {
			return nil, err
		}
		output.Items = append(output.Items, model.QueueOverviewItem{Queue: queue, Name: queueNames[queue],
			Total: stats.Total, Pending: stats.Pending, Processing: stats.Processing, Failed: stats.Failed,
			OldestPendingSeconds: stats.OldestPendingSeconds, LatestError: safeQueueError(stats.LatestError)})
	}
	return output, nil
}

func (s *Service) queueStats(ctx context.Context, queue string) (jobmodel.QueueStats, error) {
	if queue == QueueJobExecution || queue == QueueJobAlert {
		return jobService.JobCenter().QueueStats(ctx, queue)
	}
	var stats jobmodel.QueueStats
	tenantID := bizctx.TenantID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var query string
		switch queue {
		case QueueAttachment:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status IN ('pending','provisioning')) AS pending,
				COUNT(*) FILTER (WHERE status='processing') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(created_at) FILTER (WHERE status IN ('pending','provisioning'))))::bigint,0) AS oldest_pending_seconds,
				COALESCE((SELECT error FROM sys_attachment_delete_queue f WHERE f.tenant_id=$1 AND f.status='failed' ORDER BY f.created_at DESC,f.id DESC LIMIT 1),'') AS latest_error
			 FROM sys_attachment_delete_queue WHERE tenant_id=$1`
		case QueueExport:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status='queued') AS pending,
				COUNT(*) FILTER (WHERE status='running') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(created_at) FILTER (WHERE status='queued')))::bigint,0) AS oldest_pending_seconds,
				COALESCE((SELECT error FROM sys_export_task f WHERE f.tenant_id=$1 AND f.created_by=$2 AND f.status='failed' AND f.deleted_at IS NULL ORDER BY f.created_at DESC,f.id DESC LIMIT 1),'') AS latest_error
			 FROM sys_export_task WHERE tenant_id=$1 AND created_by=$2 AND deleted_at IS NULL`
			// 导出文件含业务数据，与导出任务页一致只统计本人创建的任务。
			return tx.Ctx(ctx).Raw(query, tenantID, bizctx.UserID(ctx)).Scan(&stats)
		case QueueMonitorDelivery:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status='queued') AS pending,
				COUNT(*) FILTER (WHERE status='sending') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(created_at) FILTER (WHERE status='queued')))::bigint,0) AS oldest_pending_seconds,
				COALESCE((SELECT error FROM monitor_alert_delivery f WHERE f.tenant_id=$1 AND f.status='failed' ORDER BY f.created_at DESC,f.id DESC LIMIT 1),'') AS latest_error
			 FROM monitor_alert_delivery WHERE tenant_id=$1`
		default:
			return inputError("不支持的队列类型")
		}
		return tx.Ctx(ctx).Raw(query, tenantID).Scan(&stats)
	})
	return stats, err
}

func (s *Service) List(ctx context.Context, input *model.QueueListInput) (*model.QueueListOutput, error) {
	if _, ok := queueNames[input.Queue]; !ok {
		return nil, inputError("不支持的队列类型")
	}
	if err := ensureQueueAccess(ctx, input.Queue, "list"); err != nil {
		return nil, err
	}
	switch input.Queue {
	case QueueJobExecution:
		result, err := jobService.JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: input.Page, PageSize: input.PageSize}, Status: input.Status})
		if err != nil {
			return nil, err
		}
		output := &model.QueueListOutput{Items: make([]model.QueueItem, 0, len(result.Items)), Total: result.Total}
		for _, item := range result.Items {
			output.Items = append(output.Items, queueItem(input.Queue, item.Id, item.JobName, item.Status, 0, item.Error, item.ScheduledAt, latestNonEmpty(item.FinishedAt, item.StartedAt)))
		}
		return output, nil
	case QueueJobAlert:
		result, err := jobService.JobCenter().AlertEventList(ctx, jobmodel.AlertEventListInput{PageInput: jobmodel.PageInput{Page: input.Page, PageSize: input.PageSize}, Status: input.Status})
		if err != nil {
			return nil, err
		}
		output := &model.QueueListOutput{Items: make([]model.QueueItem, 0, len(result.Items)), Total: result.Total}
		for _, item := range result.Items {
			subject := strings.TrimSpace(item.JobName + " / " + item.Channel)
			output.Items = append(output.Items, queueItem(input.Queue, item.Id, subject, item.Status, item.RetryCount, item.ErrorMessage, item.CreatedAt, latestNonEmpty(item.SentAt, item.ScheduledAt)))
		}
		return output, nil
	default:
		return s.listCoreQueue(ctx, input)
	}
}

func (s *Service) listCoreQueue(ctx context.Context, input *model.QueueListInput) (*model.QueueListOutput, error) {
	tenantID := bizctx.TenantID(ctx)
	output := &model.QueueListOutput{Items: []model.QueueItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		switch input.Queue {
		case QueueAttachment:
			query := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID})
			if input.Status != "" {
				query = query.Where(do.SysAttachmentDeleteQueue{Status: input.Status})
			}
			total, err := query.Count()
			if err != nil {
				return err
			}
			output.Total = total
			var rows []struct {
				Id           int64       `json:"id"`
				AttachmentId int64       `json:"attachment_id"`
				Status       string      `json:"status"`
				Error        string      `json:"error"`
				RetryCount   int         `json:"retry_count"`
				CreatedAt    *gtime.Time `json:"created_at"`
				ProcessedAt  *gtime.Time `json:"processed_at"`
			}
			if err = query.Fields("id,attachment_id,status,error,retry_count,created_at,processed_at").Order("created_at DESC,id DESC").
				Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				output.Items = append(output.Items, queueItem(input.Queue, row.Id, fmt.Sprintf("附件 %d", row.AttachmentId), row.Status,
					row.RetryCount, row.Error, formatTime(row.CreatedAt), formatTime(row.ProcessedAt)))
			}
		case QueueExport:
			query := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: tenantID, CreatedBy: bizctx.UserID(ctx)})
			if input.Status != "" {
				query = query.Where(do.SysExportTask{Status: input.Status})
			}
			total, err := query.Count()
			if err != nil {
				return err
			}
			output.Total = total
			var rows []struct {
				Id         int64       `json:"id"`
				ExportType string      `json:"export_type"`
				FileName   string      `json:"file_name"`
				Status     string      `json:"status"`
				Error      string      `json:"error"`
				CreatedAt  *gtime.Time `json:"created_at"`
				UpdatedAt  *gtime.Time `json:"updated_at"`
			}
			if err = query.Fields("id,export_type,file_name,status,error,created_at,updated_at").Order("created_at DESC,id DESC").
				Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				subject := row.ExportType
				if row.FileName != "" {
					subject += " / " + row.FileName
				}
				output.Items = append(output.Items, queueItem(input.Queue, row.Id, subject, row.Status, 0, row.Error, formatTime(row.CreatedAt), formatTime(row.UpdatedAt)))
			}
		case QueueMonitorDelivery:
			query := dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{TenantId: tenantID})
			if input.Status != "" {
				query = query.Where(do.MonitorAlertDelivery{Status: input.Status})
			}
			total, err := query.Count()
			if err != nil {
				return err
			}
			output.Total = total
			var rows []struct {
				Id             int64       `json:"id"`
				IncidentId     int64       `json:"incident_id"`
				Channel        string      `json:"channel"`
				ReceiverMasked string      `json:"receiver_masked"`
				Status         string      `json:"status"`
				RetryCount     int         `json:"retry_count"`
				Error          string      `json:"error"`
				CreatedAt      *gtime.Time `json:"created_at"`
				UpdatedAt      *gtime.Time `json:"updated_at"`
			}
			if err = query.Fields("id,incident_id,channel,receiver_masked,status,retry_count,error,created_at,updated_at").
				Order("created_at DESC,id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				subject := fmt.Sprintf("事件 %d / %s / %s", row.IncidentId, row.Channel, row.ReceiverMasked)
				output.Items = append(output.Items, queueItem(input.Queue, row.Id, subject, row.Status, row.RetryCount, row.Error,
					formatTime(row.CreatedAt), formatTime(row.UpdatedAt)))
			}
		}
		return nil
	})
	return output, err
}

func (s *Service) Retry(ctx context.Context, queue string, id int64) (*model.QueueActionOutput, error) {
	if err := ensureQueueAccess(ctx, queue, "retry"); err != nil {
		return nil, err
	}
	switch queue {
	case QueueJobExecution:
		result, err := jobService.JobCenter().ExecutionRetry(ctx, jobmodel.ExecutionActionInput{Id: id, Reason: "从业务队列运维页重试", OperatorId: bizctx.UserID(ctx)})
		if err != nil {
			return nil, err
		}
		return &model.QueueActionOutput{NewId: result.ExecutionId}, nil
	case QueueJobAlert:
		return &model.QueueActionOutput{}, jobService.JobCenter().AlertEventRetry(ctx, id)
	case QueueExport:
		return &model.QueueActionOutput{}, exporttask.ExportTask().Retry(ctx, id)
	case QueueAttachment:
		return &model.QueueActionOutput{}, s.updateCoreStatus(ctx, queue, id, []string{"failed"}, do.SysAttachmentDeleteQueue{Status: "pending", RetryCount: 0, Error: "", ProcessedAt: nil})
	case QueueMonitorDelivery:
		return &model.QueueActionOutput{}, s.updateCoreStatus(ctx, queue, id, []string{"failed"}, do.MonitorAlertDelivery{Status: "queued", RetryCount: 0, Error: "", ScheduledAt: gtime.Now()})
	default:
		return nil, inputError("不支持的队列类型")
	}
}

func (s *Service) Cancel(ctx context.Context, queue string, id int64) error {
	if err := ensureQueueAccess(ctx, queue, "cancel"); err != nil {
		return err
	}
	switch queue {
	case QueueJobExecution:
		return jobService.JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: id, Reason: "从业务队列运维页取消", OperatorId: bizctx.UserID(ctx)})
	case QueueJobAlert:
		return jobService.JobCenter().AlertEventCancel(ctx, id)
	case QueueExport:
		return exporttask.ExportTask().Cancel(ctx, id)
	case QueueAttachment:
		return s.updateCoreStatus(ctx, queue, id, []string{"pending", "provisioning", "processing"}, do.SysAttachmentDeleteQueue{Status: "cancelled", Error: "已由管理员取消", ProcessedAt: gtime.Now()})
	case QueueMonitorDelivery:
		return s.updateCoreStatus(ctx, queue, id, []string{"queued", "sending"}, do.MonitorAlertDelivery{Status: "cancelled", Error: "已由管理员取消"})
	default:
		return inputError("不支持的队列类型")
	}
}

func (s *Service) updateCoreStatus(ctx context.Context, queue string, id int64, from []string, data any) error {
	tenantID := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var result sql.Result
		var err error
		switch queue {
		case QueueAttachment:
			result, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{Id: id, TenantId: tenantID}).WhereIn("status", from).Data(data).Update()
		case QueueMonitorDelivery:
			result, err = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx).Where(do.MonitorAlertDelivery{Id: id, TenantId: tenantID}).WhereIn("status", from).Data(data).Update()
		default:
			return inputError("不支持的队列类型")
		}
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != 1 {
			return inputError("队列项不存在或状态已变化")
		}
		return nil
	})
}

func queueItem(queue string, id int64, subject, status string, retries int, errorText, createdAt, updatedAt string) model.QueueItem {
	return model.QueueItem{Queue: queue, Id: id, Subject: subject, Status: status, RetryCount: retries,
		Error: safeQueueError(errorText), CreatedAt: createdAt, UpdatedAt: updatedAt,
		CanRetry: canRetryQueueStatus(queue, status), CanCancel: canCancelQueueStatus(queue, status)}
}

func canRetryQueueStatus(queue, status string) bool {
	switch queue {
	case QueueJobExecution:
		return status == "failed" || status == "timed_out" || status == "cancelled"
	case QueueJobAlert, QueueAttachment, QueueExport, QueueMonitorDelivery:
		return status == "failed"
	default:
		return false
	}
}

func canCancelQueueStatus(queue, status string) bool {
	switch queue {
	case QueueJobExecution:
		return status == "queued" || status == "dispatching" || status == "running" || status == "cancelling"
	case QueueJobAlert, QueueMonitorDelivery:
		return status == "queued" || status == "sending"
	case QueueAttachment:
		return status == "pending" || status == "provisioning" || status == "processing"
	case QueueExport:
		return status == "queued" || status == "running"
	default:
		return false
	}
}

func safeQueueError(err string) string {
	value := safelog.DiagnosticError(fmt.Errorf("%s", strings.TrimSpace(err)))
	if strings.TrimSpace(err) == "" {
		return ""
	}
	value = queueURLPattern.ReplaceAllStringFunc(value, func(raw string) string {
		parsed, parseErr := url.Parse(strings.TrimRight(raw, ".,;"))
		if parseErr != nil || parsed.Scheme == "" || parsed.Host == "" {
			return "[REDACTED URL]"
		}
		parsed.RawQuery, parsed.Fragment, parsed.User = "", "", nil
		return parsed.String()
	})
	if len(value) > 500 {
		value = value[:500]
	}
	return value
}

func formatTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func latestNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
