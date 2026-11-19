package queueops

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"slices"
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
	"vogo/internal/security/safelog"
	systemservice "vogo/internal/service/system"
	"vogo/internal/service/system/exporttask"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

// 业务队列只运维平台自身的后台队列；任务中心的执行记录与告警投递在任务中心处理。
const (
	QueueAttachment      = "attachment_delete"
	QueueExport          = "export_task"
	QueueMonitorDelivery = "monitor_alert_delivery"
)

// businessQueues 按概览展示顺序列出可查询和操作的队列；队列名称由前端按语言显示。
var businessQueues = []string{QueueAttachment, QueueExport, QueueMonitorDelivery}

var queueURLPattern = regexp.MustCompile(`https?://[^\s]+`)

type Service struct{}

var service = &Service{}

func QueueOps() *Service {
	return service
}

func inputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

// queueStats 是单个队列的概览统计。
type queueStats struct {
	Total                int
	Pending              int
	Processing           int
	Failed               int
	OldestPendingSeconds int64
	LatestError          string
}

func (s *Service) Overview(ctx context.Context) (*model.QueueOverviewOutput, error) {
	output := &model.QueueOverviewOutput{Items: make([]model.QueueOverviewItem, 0, len(businessQueues))}
	for _, queue := range businessQueues {
		stats, err := s.queueStats(ctx, queue)
		if err != nil {
			return nil, err
		}
		output.Items = append(output.Items, model.QueueOverviewItem{Queue: queue,
			Total: stats.Total, Pending: stats.Pending, Processing: stats.Processing, Failed: stats.Failed,
			OldestPendingSeconds: stats.OldestPendingSeconds, LatestError: safeQueueError(stats.LatestError)})
	}
	return output, nil
}

func (s *Service) queueStats(ctx context.Context, queue string) (queueStats, error) {
	var stats queueStats
	tenantID := bizctx.TenantID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var query string
		switch queue {
		case QueueAttachment:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status IN ('pending','provisioning')) AS pending,
				COUNT(*) FILTER (WHERE status='processing') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(queued_at) FILTER (WHERE status IN ('pending','provisioning'))))::bigint,0) AS oldest_pending_seconds,
				COALESCE((SELECT error FROM sys_attachment_delete_queue f WHERE f.tenant_id=$1 AND f.status='failed' ORDER BY f.created_at DESC,f.id DESC LIMIT 1),'') AS latest_error
			 FROM sys_attachment_delete_queue WHERE tenant_id=$1`
		case QueueExport:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status='queued') AS pending,
				COUNT(*) FILTER (WHERE status='running') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(queued_at) FILTER (WHERE status='queued')))::bigint,0) AS oldest_pending_seconds,
				COALESCE((SELECT error FROM sys_export_task f WHERE f.tenant_id=$1 AND f.created_by=$2 AND f.status='failed' AND f.deleted_at IS NULL ORDER BY f.created_at DESC,f.id DESC LIMIT 1),'') AS latest_error
			 FROM sys_export_task WHERE tenant_id=$1 AND created_by=$2 AND deleted_at IS NULL`
			// 导出文件含业务数据，与导出任务页一致只统计本人创建的任务。
			return tx.Ctx(ctx).Raw(query, tenantID, bizctx.UserID(ctx)).Scan(&stats)
		case QueueMonitorDelivery:
			query = `SELECT COUNT(*) AS total,
				COUNT(*) FILTER (WHERE status='queued') AS pending,
				COUNT(*) FILTER (WHERE status='sending') AS processing,
				COUNT(*) FILTER (WHERE status='failed') AS failed,
				COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(scheduled_at) FILTER (WHERE status='queued' AND scheduled_at<=NOW())))::bigint,0) AS oldest_pending_seconds,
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
	if !slices.Contains(businessQueues, input.Queue) {
		return nil, inputError("不支持的队列类型")
	}
	return s.listCoreQueue(ctx, input)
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
			if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
				query = query.Where("attachment_id::text = ?", keyword)
			}
			total, err := query.Count()
			if err != nil {
				return err
			}
			output.Total = total
			var rows []struct {
				Id             int64       `json:"id"`
				AttachmentId   int64       `json:"attachment_id"`
				Status         string      `json:"status"`
				Error          string      `json:"error"`
				RetryCount     int         `json:"retry_count"`
				PurgeRequested bool        `json:"purge_requested"`
				CreatedAt      *gtime.Time `json:"created_at"`
				ProcessedAt    *gtime.Time `json:"processed_at"`
			}
			if err = query.Fields("id,attachment_id,status,error,retry_count,purge_requested,created_at,processed_at").Order("created_at DESC,id DESC").
				Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				item := queueItem(input.Queue, row.Id, fmt.Sprintf("附件 %d", row.AttachmentId), row.Status,
					row.RetryCount, row.Error, formatTime(row.CreatedAt), formatTime(row.ProcessedAt))
				item.CanCancel = item.CanCancel && row.PurgeRequested
				output.Items = append(output.Items, item)
			}
		case QueueExport:
			query := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: tenantID, CreatedBy: bizctx.UserID(ctx)})
			if input.Status != "" {
				query = query.Where(do.SysExportTask{Status: input.Status})
			}
			if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
				pattern := "%" + keyword + "%"
				query = query.Where("(export_type ILIKE ? OR file_name ILIKE ?)", pattern, pattern)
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
			if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
				pattern := "%" + keyword + "%"
				query = query.Where("(incident_id::text = ? OR channel ILIKE ? OR receiver_masked ILIKE ?)", keyword, pattern, pattern)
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

// Retry 把选中的失败项重新排队；任一项已不是失败状态时整批都不改动。
// sessionVersion 是操作人当前的登录会话版本，导出任务按它重新执行。
func (s *Service) Retry(ctx context.Context, queue string, ids []int64, sessionVersion int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, _ gdb.TX) error {
		for _, id := range ids {
			if err := s.retryOne(ctx, queue, id, sessionVersion); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) retryOne(ctx context.Context, queue string, id, sessionVersion int64) error {
	switch queue {
	case QueueExport:
		return exporttask.ExportTask().Retry(ctx, id, sessionVersion)
	case QueueAttachment:
		// do 结构里的 nil 不会写入，清空上次的处理时间要用普通结构。
		return s.updateCoreStatus(ctx, queue, id, []string{"failed"}, struct {
			Status      string      `orm:"status"`
			RetryCount  int         `orm:"retry_count"`
			Error       string      `orm:"error"`
			ProcessedAt any         `orm:"processed_at"`
			QueuedAt    *gtime.Time `orm:"queued_at"`
		}{Status: "pending", QueuedAt: gtime.Now()})
	case QueueMonitorDelivery:
		return s.updateCoreStatus(ctx, queue, id, []string{"failed"}, do.MonitorAlertDelivery{Status: "queued", RetryCount: 0, Error: "", ScheduledAt: gtime.Now()})
	default:
		return inputError("不支持的队列类型")
	}
}

func (s *Service) Cancel(ctx context.Context, queue string, id int64) error {
	switch queue {
	case QueueExport:
		return exporttask.ExportTask().Cancel(ctx, id)
	case QueueAttachment:
		return s.cancelAttachmentQueueItem(ctx, id)
	case QueueMonitorDelivery:
		return s.updateCoreStatus(ctx, queue, id, cancellableQueueStatuses(queue), do.MonitorAlertDelivery{Status: "cancelled", Error: "已由管理员取消"})
	default:
		return inputError("不支持的队列类型")
	}
}

// cancelAttachmentQueueItem 撤回待处理的永久删除申请，文件留在回收站、可以恢复。其他清理针对的都是
// 已无附件记录指向的对象（上传登记失败的残留、替换后的旧内容），不计存储配额，撤销后会成为绕过配额的孤儿对象，不能撤销。
func (s *Service) cancelAttachmentQueueItem(ctx context.Context, id int64) error {
	tenantID := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		row, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{Id: id, TenantId: tenantID}).
			WhereIn("status", cancellableQueueStatuses(QueueAttachment)).Fields("attachment_id,purge_requested").LockUpdate().One()
		if err != nil {
			return err
		}
		if row.IsEmpty() {
			return inputError("队列项不存在或状态已变化")
		}
		if !row["purge_requested"].Bool() {
			return inputError("无主文件的清理不能撤销，只有永久删除申请可以撤回")
		}
		generated, err := systemservice.IsSystemDeletedAttachmentTx(ctx, tx, tenantID, row["attachment_id"].Int64())
		if err != nil {
			return err
		}
		if generated {
			return inputError("系统生成的文件到期清理不能撤回")
		}
		_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{Id: id, TenantId: tenantID}).
			Data(do.SysAttachmentDeleteQueue{Status: systemservice.AttachmentQueueStatusDone, PurgeRequested: false, Error: "已由管理员撤回永久删除，文件保留在回收站", ProcessedAt: gtime.Now()}).Update()
		return err
	})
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
	case QueueAttachment, QueueExport, QueueMonitorDelivery:
		return status == "failed"
	default:
		return false
	}
}

func canCancelQueueStatus(queue, status string) bool {
	return slices.Contains(cancellableQueueStatuses(queue), status)
}

// cancellableQueueStatuses 可以取消的队列状态。失败的告警投递仍会自动重试，所以可以取消；
// 上传中的附件记录要等上传完成登记，取消后已上传的对象没有记录指向它，所以不能取消。
func cancellableQueueStatuses(queue string) []string {
	switch queue {
	case QueueMonitorDelivery:
		return []string{"queued", "sending", "failed"}
	case QueueAttachment:
		// 处理中的清理可能已经删掉了对象，取消会让记录和实际状态不一致，只能等它结束。
		return []string{"pending"}
	case QueueExport:
		return []string{"queued", "running"}
	default:
		return nil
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
