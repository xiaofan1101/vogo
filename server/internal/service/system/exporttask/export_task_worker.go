package exporttask

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	memberservice "vogo/internal/service/member"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemcsvio "vogo/internal/service/system/csvio"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
)

func (s *Service) ProcessQueued(ctx context.Context) error {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		for range 5 {
			task, claimed, err := s.claimNext(ctx, scope.Id)
			if err != nil {
				return err
			}
			if !claimed {
				break
			}
			if err = s.processClaimed(ctx, task); err != nil {
				if finishErr := s.failClaimed(ctx, task, err); finishErr != nil {
					return inputerror.Wrap(finishErr, "export.task_fail_record_failed", i18n.Params{"task": task.Id, "cause": err})
				}
			}
		}
	}
	return nil
}

func (s *Service) claimNext(ctx context.Context, tenantID string) (entity.SysExportTask, bool, error) {
	var task entity.SysExportTask
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: tenantID, Status: "running"}).
			Where("started_at < ?", time.Now().Add(-30*time.Minute)).Data(do.SysExportTask{Status: "queued", Progress: 0,
			StartedAt: nil, Error: "export.lease_expired_requeued", TextParams: i18n.ParamsJSON(nil)}).Update(); err != nil {
			return err
		}
		// Use TX.GetScan: Model.Scan into a struct appends LIMIT 1 to the UPDATE.
		if err := tx.Ctx(ctx).GetScan(&task, `
			UPDATE sys_export_task
			   SET status='running', progress=5, started_at=NOW(), finished_at=NULL, error='', text_params='{}', updated_at=NOW()
			 WHERE id = (
			       SELECT id FROM sys_export_task
			        WHERE tenant_id=$1 AND status='queued' AND deleted_at IS NULL
			        ORDER BY created_at ASC, id ASC
			        FOR UPDATE SKIP LOCKED LIMIT 1
			 )
			 RETURNING *`, tenantID); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	return task, task.Id > 0, err
}

func (s *Service) processClaimed(ctx context.Context, task entity.SysExportTask) error {
	envelope, err := decodeExportTaskEnvelope(task.Query)
	if err != nil {
		return err
	}
	permissions, ok := exportTypePermissions[task.ExportType]
	if !ok {
		return exportTaskInputError("export.type_unsupported")
	}
	if err := ensureExportTenantAllowed(task.TenantId, task.ExportType); err != nil {
		return err
	}
	workerCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: task.TenantId, UserID: envelope.ActorUserId, Language: envelope.Language})
	if err = systemsession.ValidateAdminCSVExportActor(workerCtx, task.TenantId, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
		return err
	}
	allowed, err := canExportResource(workerCtx, envelope.ActorUserId, permissions)
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "export.permission_revoked")
	}
	// 生成前记下数据范围：文件内容不超出这个范围，下载时据此复核。
	dataScope, err := currentExportDataScope(workerCtx, task.ExportType)
	if err != nil {
		return err
	}
	artifact, err := buildExportTaskFile(workerCtx, task.ExportType, envelope)
	if err != nil {
		return err
	}
	attachmentID, storeErr := s.attachmentSvc.StoreGeneratedCSV(workerCtx, artifact.Download, artifact.Size, artifact.FileName)
	closeErr := artifact.Download.Close()
	if err = errors.Join(storeErr, closeErr); err != nil {
		if attachmentID > 0 {
			err = errors.Join(err, deleteUnlinkedExportFile(workerCtx, task.TenantId, attachmentID))
		}
		return err
	}
	envelope.FieldRefs = artifact.Download.FieldRefs
	if envelope.SortBy != "" {
		envelope.FieldRefs = append(envelope.FieldRefs, fieldpolicy.ExportResources[task.ExportType]+"."+envelope.SortBy)
	}
	envelope.DataScope = &dataScope
	retentionDays := s.configSvc.RuntimeIntForTenant(workerCtx, task.TenantId, "export.retentionDays", 7)
	if retentionDays < 1 {
		retentionDays = 1
	}
	if retentionDays > 90 {
		retentionDays = 90
	}
	err = tenancy.WithTenantContext(workerCtx, task.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, task.TenantId, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
			return err
		}
		if err := systemaccess.CheckExportFieldRefs(ctx, envelope.FieldRefs); err != nil {
			return err
		}
		if err := ensureExportDataScopeNotWidened(ctx, task.ExportType, dataScope); err != nil {
			return err
		}
		result, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: task.Id, TenantId: task.TenantId, Status: "running"}).
			Data(do.SysExportTask{Query: gjson.New(envelope), Status: "succeeded", Progress: 100, RowCount: artifact.RowCount, FileName: artifact.FileName,
				AttachmentId: attachmentID, ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Duration(retentionDays) * 24 * time.Hour)),
				FinishedAt: gtime.Now(), Error: "", TextParams: i18n.ParamsJSON(nil)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return exportTaskInputError("export.task_state_changed")
		}
		return nil
	})
	if err != nil {
		return errors.Join(err, deleteUnlinkedExportFile(workerCtx, task.TenantId, attachmentID))
	}
	notifyExportFinished(workerCtx, task, exportOutcome{Succeeded: true, RowCount: artifact.RowCount, RetentionDays: retentionDays})
	return nil
}

// unlinkedExportFileCleanupTimeout 是导出失败后删除已登记、未写入导出任务的文件的时限。
const unlinkedExportFileCleanupTimeout = 10 * time.Second

// deleteUnlinkedExportFile 删除没能写入导出任务的导出文件。任务上下文可能正是因为取消或超时才失败，沿用它会让删除也失败、
// 留下没有导出任务引用的文件；这里脱离任务上下文的取消，在独立时限内完成。仍然失败时由维护任务按孤儿文件兜底清理。
func deleteUnlinkedExportFile(ctx context.Context, tenantID string, attachmentID int64) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlinkedExportFileCleanupTimeout)
	defer cancel()
	return systemattachment.Default().DeleteGeneratedForTenant(cleanupCtx, tenantID, []int64{attachmentID})
}

func (s *Service) failClaimed(ctx context.Context, task entity.SysExportTask, cause error) error {
	reason := exportFailureReason(ctx, task, cause)
	var failed bool
	err := tenancy.WithTenantContext(ctx, task.TenantId, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: task.Id, TenantId: task.TenantId, Status: "running"}).
			Data(do.SysExportTask{Status: "failed", Progress: 0, Error: reason.Key, TextParams: i18n.ParamsJSON(reason.Params), FinishedAt: gtime.Now()}).Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		failed = affected > 0
		return err
	})
	if err == nil && failed {
		notifyExportFinished(ctx, task, exportOutcome{Reason: reason})
	}
	return err
}

// exportFailureReasonMaxRunes 是失败原因里原文（没有登记编码的报错文字）的最大字符数，与队列、短信记录的错误一致。
const exportFailureReasonMaxRunes = 500

// exportFailureReason 返回写进导出任务的失败原因（编码和参数），读出时按查看人的语言渲染。只保留可以给用户看的原因：
// 能告诉调用方的报错用它自己的编码和参数；其余是内部错误，堆栈、SQL 等细节写服务端日志，原因改为通用提示。
func exportFailureReason(ctx context.Context, task entity.SysExportTask, cause error) i18n.Message {
	if inputerror.IsClientErrorCode(gerror.Code(cause).Code()) {
		return safelog.PublicMessage(cause, exportFailureReasonMaxRunes)
	}
	g.Log().Warningf(ctx, "导出任务失败 tenant=%s task=%d error=%s", task.TenantId, task.Id, safelog.DiagnosticError(cause))
	return i18n.M("export.failed_retry_later")
}

// storedTextParams 返回参数列的 JSON 文本，没有参数时为空。
func storedTextParams(params *gjson.Json) string {
	if params == nil {
		return ""
	}
	return params.MustToJsonString()
}

type exportTaskArtifact struct {
	Download *systemcsvio.CSVDownload
	Size     int64
	RowCount int
	FileName string
}

// 预检、创建、重试和任务执行均按当前操作者的字段权限重新解析排序。
func (e exportTaskEnvelope) sortedContext(ctx context.Context, kind string) (context.Context, error) {
	if e.SortBy == "" && e.SortDirection == "" {
		return ctx, nil
	}
	resource := map[string]string{
		"balance_log":      "memberBalanceLog",
		"checkin":          "memberCheckin",
		"contract":         "tenantContract",
		"cron_log":         "cronLog",
		"dict_data":        "dictData",
		"dict_type":        "dictType",
		"invoice":          "tenantInvoice",
		"login_log":        "loginLog",
		"member_group":     "memberGroup",
		"member_level":     "memberLevel",
		"member_login_log": "memberLoginLog",
		"member_notice":    "memberNotice",
		"oper_log":         "operLog",
		"order":            "tenantOrder",
		"payment":          "tenantPayment",
		"points_log":       "memberPointsLog",
		"refund":           "tenantRefund",
		"sms_log":          "smsLog",
		"tenant_package":   "tenantPackage",
	}[kind]
	if resource == "" {
		resource = kind
	}
	owner := fieldpolicy.ExportResources[kind]
	if listSources[kind].generated {
		resource = owner
	}
	if owner == "" {
		return ctx, fieldpolicy.Denied()
	}
	ctx, err := systemaccess.PrepareExportReadContext(ctx, owner, e.Filters)
	if err != nil {
		return ctx, err
	}
	return listfilter.WithSort(ctx, resource, e.SortBy, e.SortDirection)
}

func buildExportTaskFile(ctx context.Context, exportType string, envelope exportTaskEnvelope) (*exportTaskArtifact, error) {
	// 导出只要知道有没有超过 maxExportTaskRows：列表的总数最多数到上限加一条就停，不把整个租户的行数一遍。
	ctx = pgmodel.WithListTotalLimit(ctx, maxExportTaskRows)
	ctx, err := envelope.sortedContext(ctx, exportType)
	if err != nil {
		return nil, err
	}
	if source, ok := listSources[exportType]; ok {
		return source.build(ctx, exportType, envelope)
	}
	switch exportType {
	case "user":
		input := userExportInput(envelope)
		first, err := systemuser.Default().ExportCSVPage(ctx, input, 1)
		if err != nil {
			return nil, err
		}
		if first.Total > maxExportTaskRows {
			return nil, exportTaskInputError("export.too_many_rows")
		}
		input.ExpectedTotal = &first.Total
		download, size, err := systemuser.Default().ExportCSV(ctx, input)
		return preparedExportTaskArtifact(download, size, err, first.Total, "users.csv")
	case "member":
		input := memberExportInput(envelope)
		first, err := memberSvc.ExportCSVPage(ctx, input, 1)
		if err != nil {
			return nil, err
		}
		if first.Total > maxExportTaskRows {
			return nil, exportTaskInputError("export.too_many_rows")
		}
		input.ExpectedTotal = &first.Total
		download, size, err := memberSvc.ExportCSV(ctx, input)
		return preparedExportTaskArtifact(download, size, err, first.Total, "members.csv")
	case "oper_log", "login_log":
		return buildLogExportTaskFile(ctx, exportType, envelope)
	default:
		return nil, exportTaskInputError("export.type_unsupported")
	}
}

// memberExportInput 会员列表不选状态时传 -1 表示不过滤，导出没带状态时同样不过滤。
func memberExportInput(envelope exportTaskEnvelope) model.MemberCSVExportInput {
	filters := envelope.Filters
	status := -1
	if value, ok := filters["status"]; ok {
		status = gconv.Int(value)
	}
	return model.MemberCSVExportInput{Filters: gconv.String(filters["filters"]), ActorUserId: envelope.ActorUserId, ActorSessionVersion: envelope.ActorSessionVersion,
		Keyword: gconv.String(filters["keyword"]), Status: status, LevelId: gconv.Int64(filters["levelId"]), GroupId: gconv.Int64(filters["groupId"])}
}

func preparedExportTaskArtifact(download *systemcsvio.CSVDownload, size int64, err error, rowCount int, fileName string) (*exportTaskArtifact, error) {
	if err != nil {
		if download != nil {
			err = errors.Join(err, download.Close())
		}
		return nil, err
	}
	if download == nil || size < 0 || size > systemcsvio.MaxCSVExportBytes {
		if download != nil {
			_ = download.Close()
		}
		return nil, exportTaskInputError("export.file_too_large")
	}
	return &exportTaskArtifact{Download: download, Size: size, RowCount: rowCount, FileName: fileName}, nil
}

// exportSnapshotEnd 日志按时间倒序分页导出；没有结束时间时以导出开始时刻为界，导出期间新写入的日志不会让后面的页错位。
func exportSnapshotEnd(started time.Time) string {
	return started.Format("2006-01-02T15:04:05.000000Z07:00")
}

func buildLogExportTaskFile(ctx context.Context, exportType string, envelope exportTaskEnvelope) (*exportTaskArtifact, error) {
	filters := envelope.Filters
	snapshotEnd := exportSnapshotEnd(time.Now())
	var total, written int
	download, size, err := systemaccess.PrepareFieldCSVDownload(ctx, fieldpolicy.ExportResources[exportType], func(writer *systemcsvio.CsvDownloadWriter) error {
		if exportType == "oper_log" {
			if err := writer.WriteHeader("oper_log", systemaccess.ExportFieldColumns["oper_log"]); err != nil {
				return err
			}
			for page := 1; ; page++ {
				if err := systemsession.ValidateAdminCSVExportActor(ctx, bizctx.TenantIDOrDefault(ctx), envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
					return err
				}
				result, err := exportOperLogPage(ctx, envelope, snapshotEnd, operLogInput(filters, page, exportTaskPageSize))
				if err != nil {
					return err
				}
				if page > 1 && total != result.Total || len(result.Items) != min(exportTaskPageSize, result.Total-written) {
					return exportTaskInputError("export.data_scope_changed")
				}
				total = result.Total
				if total > maxExportTaskRows {
					return exportTaskInputError("export.too_many_rows")
				}
				for _, item := range result.Items {
					if err := writer.Write([]string{strconv.FormatInt(item.Id, 10), item.Title, item.Method, item.Url, item.Ip,
						item.UserAgent, writer.ValueName("operation_status", strconv.Itoa(item.Status)), strconv.Itoa(item.Duration), strconv.FormatInt(item.UserId, 10), item.Username, item.CreatedAt.String()}); err != nil {
						return err
					}
					written++
				}
				if page*exportTaskPageSize >= total {
					break
				}
			}
			return nil
		}

		if err := writer.WriteHeader("login_log", systemaccess.ExportFieldColumns["login_log"]); err != nil {
			return err
		}
		for page := 1; ; page++ {
			if err := systemsession.ValidateAdminCSVExportActor(ctx, bizctx.TenantIDOrDefault(ctx), envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
				return err
			}
			result, err := exportLoginLogPage(ctx, envelope, snapshotEnd, loginLogInput(filters, page, exportTaskPageSize))
			if err != nil {
				return err
			}
			if page > 1 && total != result.Total || len(result.Items) != min(exportTaskPageSize, result.Total-written) {
				return exportTaskInputError("export.data_scope_changed")
			}
			total = result.Total
			if total > maxExportTaskRows {
				return exportTaskInputError("export.too_many_rows")
			}
			for _, item := range result.Items {
				if err := writer.Write([]string{strconv.FormatInt(item.Id, 10), item.Username, item.Ip, item.Location,
					item.Browser, item.Os, writer.ValueName("login_status", strconv.Itoa(item.Status)), item.Msg, item.LoginTime.String(), writer.ValueName("login_alert", item.AlertReason)}); err != nil {
					return err
				}
				written++
			}
			if page*exportTaskPageSize >= total {
				break
			}
		}
		return nil
	})
	return preparedExportTaskArtifact(download, size, err, written, map[bool]string{true: "operation-logs.csv", false: "login-logs.csv"}[exportType == "oper_log"])
}

// exportOperLogPage 与列表接口一样，先按字段权限检查筛选条件，隐藏字段不能用来筛选。
func exportOperLogPage(ctx context.Context, envelope exportTaskEnvelope, snapshotEnd string, input *model.OperLogListInput) (*model.OperLogListOutput, error) {
	ctx, err := systemaccess.PrepareExportReadContext(ctx, "security:oper-log", input)
	if err != nil {
		return nil, err
	}
	// 结束时间在字段权限校验之后补上：它不是用户选的筛选条件。
	bounded := *input
	if bounded.EndTime == "" {
		bounded.EndTime = snapshotEnd
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output *model.OperLogListOutput
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		output, err = operLogSvc.ListTx(ctx, tx, tenantID, &bounded)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion)
	})
	return output, err
}

// exportLoginLogPage 与列表接口一样，先按字段权限检查筛选条件，隐藏字段不能用来筛选。
func exportLoginLogPage(ctx context.Context, envelope exportTaskEnvelope, snapshotEnd string, input *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	ctx, err := systemaccess.PrepareExportReadContext(ctx, "security:login-log", input)
	if err != nil {
		return nil, err
	}
	// 结束时间在字段权限校验之后补上：它不是用户选的筛选条件。
	bounded := *input
	if bounded.EndTime == "" {
		bounded.EndTime = snapshotEnd
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var output *model.LoginLogListOutput
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		output, err = loginLogSvc.ListTx(ctx, tx, tenantID, &bounded)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion)
	})
	return output, err
}

func ProcessExportTasksCron(ctx context.Context) error {
	return exportTaskSvc.ProcessQueued(ctx)
}

var memberSvc = memberservice.NewMemberService()

var operLogSvc = systemauditlog.NewOperLogService()

var loginLogSvc = systemauditlog.NewLoginLogService()
