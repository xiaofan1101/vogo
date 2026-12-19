package exporttask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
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
	"vogo/internal/service/configcenter"
	memberservice "vogo/internal/service/member"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemcsvio "vogo/internal/service/system/csvio"
	systemmaintenance "vogo/internal/service/system/maintenance"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	maxExportTaskRows  = 50_000
	exportTaskPageSize = 500
	// 导出由后台逐个生成文件，未完成（排队或执行中）的任务按用户和租户限量，避免挤占其他人的导出。
	maxUnfinishedExportTasksPerUser   = 3
	maxUnfinishedExportTasksPerTenant = 10
)

var unfinishedExportTaskStatuses = []string{"queued", "running"}

// exportAuditPermission 允许查看全部用户的导出任务。
const exportAuditPermission = "system:export:audit"

// exportTaskEnvelope 保存在任务的 query 里。FieldRefs 与 DataScope 在文件生成后写入，
// 分别记下文件包含的字段和生成时操作人的数据范围，下载时据此复核。
type exportTaskEnvelope struct {
	SortBy              string                          `json:"sortBy,omitempty"`
	SortDirection       string                          `json:"sortDirection,omitempty"`
	FieldRefs           []string                        `json:"fieldRefs,omitempty"`
	DataScope           *systemaccess.DataScopeCoverage `json:"dataScope,omitempty"`
	ActorUserId         int64                           `json:"actorUserId"`
	ActorSessionVersion int64                           `json:"actorSessionVersion"`
	Filters             map[string]any                  `json:"filters"`
}

type sExportTask struct{}

var exportTaskService = &sExportTask{}

func ExportTask() *sExportTask {
	return exportTaskService
}

// exportTaskInputError 创建导出任务的参数报错；key 是翻译表里的编码。
func exportTaskInputError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

// exportStatusRanges 与各列表页可选的状态一致；操作日志多一个「结果待确认」（3）。
var exportStatusRanges = map[string][2]int{"user": {-1, 2}, "member": {-1, 2}, "oper_log": {0, 3}, "login_log": {0, 2}}

func normalizeExportTaskQuery(exportType string, query map[string]any) (map[string]any, error) {
	exportType = strings.ToLower(strings.TrimSpace(exportType))
	if source, ok := listSources[exportType]; ok {
		return source.normalize(query)
	}
	allowedByType := map[string]map[string]struct{}{
		"user":      {"filters": {}, "phone": {}, "email": {}, "roleId": {}, "lockedState": {}, "createdFrom": {}, "createdTo": {}, "username": {}, "realName": {}, "deptId": {}, "status": {}},
		"member":    {"filters": {}, "keyword": {}, "status": {}, "levelId": {}, "groupId": {}},
		"oper_log":  {"target": {}, "module": {}, "username": {}, "status": {}, "beginTime": {}, "endTime": {}},
		"login_log": {"username": {}, "ip": {}, "status": {}, "beginTime": {}, "endTime": {}},
	}
	allowed, ok := allowedByType[exportType]
	if !ok {
		return nil, exportTaskInputError("export.type_unsupported")
	}
	result := map[string]any{}
	for key, value := range query {
		if _, ok := allowed[key]; !ok {
			return nil, exportTaskInputError("export.query_field_unsupported", i18n.Params{"field": key})
		}
		switch key {
		case "filters":
			raw := strings.TrimSpace(gconv.String(value))
			if len(raw) > 8192 || (raw != "" && !json.Valid([]byte(raw))) {
				return nil, exportTaskInputError("export.filters_invalid")
			}
			result[key] = raw
		case "deptId", "levelId", "groupId", "roleId":
			parsed := gconv.Int64(value)
			if parsed < 0 {
				return nil, exportTaskInputError("export.query_id_invalid")
			}
			result[key] = parsed
		case "module":
			module := strings.TrimSpace(gconv.String(value))
			if module != "" && !systemauditlog.IsOperationLogModule(module) {
				return nil, exportTaskInputError("monitor.oper_module_invalid")
			}
			result[key] = module
		case "status":
			parsed := gconv.Int(value)
			statusRange := exportStatusRanges[exportType]
			if parsed < statusRange[0] || parsed > statusRange[1] {
				return nil, exportTaskInputError("export.query_status_invalid")
			}
			result[key] = parsed
		default:
			text := strings.TrimSpace(gconv.String(value))
			if len([]rune(text)) > 200 {
				return nil, exportTaskInputError("export.query_value_too_long")
			}
			result[key] = text
		}
	}
	return result, nil
}

func (s *sExportTask) prepare(ctx context.Context, input *model.ExportTaskCreateInput) (exportTaskEnvelope, error) {
	input.ExportType = strings.ToLower(strings.TrimSpace(input.ExportType))
	permissions, ok := exportTypePermissions[input.ExportType]
	if !ok {
		return exportTaskEnvelope{}, exportTaskInputError("export.type_unsupported")
	}
	if input.ActorUserId <= 0 || input.ActorUserId != bizctx.UserID(ctx) || input.ActorSessionVersion <= 0 {
		return exportTaskEnvelope{}, inputerror.New(consts.CodeNotLoggedIn, "export.login_expired")
	}
	create, err := systemaccess.HasAnyAccessCode(ctx, input.ActorUserId, []string{"system:export:create"})
	if err != nil {
		return exportTaskEnvelope{}, err
	}
	if !create {
		return exportTaskEnvelope{}, inputerror.New(consts.CodeNoPermission, "export.type_forbidden")
	}
	allowed, err := canExportResource(ctx, input.ActorUserId, permissions)
	if err != nil {
		return exportTaskEnvelope{}, err
	}
	if !allowed {
		return exportTaskEnvelope{}, inputerror.New(consts.CodeNoPermission, "export.type_forbidden")
	}
	query := maps.Clone(input.Query)
	by, direction := gconv.String(query["sortBy"]), gconv.String(query["sortDirection"])
	delete(query, "sortBy")
	delete(query, "sortDirection")
	filters, err := normalizeExportTaskQuery(input.ExportType, query)
	if err != nil {
		return exportTaskEnvelope{}, err
	}
	return exportTaskEnvelope{ActorUserId: input.ActorUserId, ActorSessionVersion: input.ActorSessionVersion, Filters: filters, SortBy: by, SortDirection: direction}, nil
}

func (s *sExportTask) Create(ctx context.Context, input *model.ExportTaskCreateInput) (int64, error) {
	envelope, err := s.prepare(ctx, input)
	if err != nil {
		return 0, err
	}
	total, err := countExportRows(ctx, input.ExportType, envelope)
	if err != nil {
		return 0, err
	}
	if err = validateExportCount(total, input.Confirmed); err != nil {
		return 0, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	taskID := snowflake.GenID()
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, input.ActorUserId, input.ActorSessionVersion); err != nil {
			return err
		}
		if err := ensureExportTaskCapacityTx(ctx, tx, tenantID, input.ActorUserId); err != nil {
			return err
		}
		_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: taskID, TenantId: tenantID,
			ExportType: input.ExportType, Query: gjson.New(envelope), Status: "queued", Progress: 0,
			CreatedBy: input.ActorUserId, UpdatedBy: input.ActorUserId}).Insert()
		return err
	})
	return taskID, err
}

// ensureExportTaskCapacityTx 在排队前统计未完成的导出任务。先在当前事务拿租户级事务锁再计数，
// 同一租户并发的创建、重试要等前一个事务提交后才计数，不会一起越过上限；锁随事务结束释放。
func ensureExportTaskCapacityTx(ctx context.Context, tx gdb.TX, tenantID string, userID int64) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":export-task-capacity"); err != nil {
		return err
	}
	unfinished := func() *gdb.Model {
		return dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: tenantID}).WhereIn("status", unfinishedExportTaskStatuses)
	}
	tenantCount, err := unfinished().Count()
	if err != nil {
		return err
	}
	userCount, err := unfinished().Where(do.SysExportTask{CreatedBy: userID}).Count()
	if err != nil {
		return err
	}
	if tenantCount >= maxUnfinishedExportTasksPerTenant || userCount >= maxUnfinishedExportTasksPerUser {
		return exportTaskInputError("export.too_many_running")
	}
	return nil
}

// exportTaskFields 是列表和详情共用的查询字段。
const exportTaskFields = "t.id,t.tenant_id,t.export_type,t.query,t.status,t.progress,t.row_count,t.file_name,t.error,t.text_params,t.expires_at,t.started_at,t.finished_at,t.created_by,t.created_at,t.updated_at,COALESCE(artifact.size,0) AS file_size,COALESCE(NULLIF(creator.real_name,''),creator.username,'') AS created_by_name"

type exportTaskRow struct {
	entity.SysExportTask
	FileSize      int64  `json:"file_size"`
	CreatedByName string `json:"created_by_name"`
}

func exportTaskQuery(ctx context.Context, tx gdb.TX, tenantID string) *gdb.Model {
	// 「未删除」条件显式写出，不用 GoFrame 给每张连表自动补：导出文件的「未删除」已在连接条件里，再在 WHERE 里补一遍恒为真，
	// 却让规划器不能去掉只为取文件大小的连表，数总数时要逐行连文件表（1 万条约 65 毫秒，去掉后约 3 毫秒）。
	// 提交人账号已删除的任务不列出（连接条件里没有「未删除」，这条 WHERE 起作用）。
	return dao.SysExportTask.Ctx(ctx).TX(tx).As("t").
		LeftJoin("sys_attachment artifact", "artifact.id=t.attachment_id AND artifact.tenant_id=t.tenant_id AND artifact.deleted_at IS NULL").
		LeftJoin("admin_user creator", "creator.id=t.created_by AND creator.tenant_id=t.tenant_id").
		Where("t.tenant_id", tenantID).
		Unscoped().WhereNull("t.deleted_at").WhereNull("creator.deleted_at")
}

// exportTaskItem 组装列表和详情的一项；失败原因存的是编码和参数，按查看人的语言渲染，参数不返回给前端。
func exportTaskItem(ctx context.Context, row exportTaskRow) (model.ExportTaskItem, error) {
	envelope, err := decodeExportTaskEnvelope(row.Query)
	if err != nil {
		return model.ExportTaskItem{}, err
	}
	return model.ExportTaskItem{Id: row.Id, ExportType: row.ExportType, Query: envelope.Filters, Status: row.Status,
		Progress: row.Progress, RowCount: row.RowCount, FileName: row.FileName, FileSize: row.FileSize,
		Error:     i18n.Stored(ctx, row.Error, storedTextParams(row.TextParams)),
		ExpiresAt: viewtime.Format(row.ExpiresAt), StartedAt: viewtime.Format(row.StartedAt), FinishedAt: viewtime.Format(row.FinishedAt),
		CreatedBy: row.CreatedBy, CreatedByName: row.CreatedByName, CreatedAt: viewtime.Format(row.CreatedAt), UpdatedAt: viewtime.Format(row.UpdatedAt)}, nil
}

// canAuditExports 判断当前用户能否查看全部用户的导出任务（只看记录，下载、取消、重试仍限提交人）。
func canAuditExports(ctx context.Context) (bool, error) {
	return systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{exportAuditPermission})
}

func (s *sExportTask) List(ctx context.Context, input *model.ExportTaskListInput) (*model.ExportTaskListOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	if input.All {
		allowed, err := canAuditExports(ctx)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, inputerror.New(consts.CodeNoPermission, "export.view_all_forbidden")
		}
	}
	// 页面列表：总数只数到 pgmodel.ListTotalCap 条，只能翻看前面这些，「全部导出」不把整个租户的导出任务数一遍。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	output := &model.ExportTaskListOutput{Items: []model.ExportTaskItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := exportTaskQuery(ctx, tx, tenantID)
		if !input.All {
			query = query.Where("t.created_by", bizctx.UserID(ctx))
		}
		if input.ExportType != "" {
			query = query.Where("t.export_type", strings.TrimSpace(input.ExportType))
		}
		if input.Status != "" {
			query = query.Where("t.status", strings.TrimSpace(input.Status))
		}
		total, totalCapped, err := pgmodel.ListTotal(ctx, query)
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, totalCapped
		var rows []exportTaskRow
		if err = query.Fields(exportTaskFields).Order(listfilter.Order(ctx, "exportTask", "t.", "t.created_at DESC, t.id DESC")).Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item, err := exportTaskItem(ctx, row)
			if err != nil {
				return err
			}
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, err
}

// Detail 返回导出任务详情；提交人可以查看自己的任务，审计权限可以查看任何人的任务。
func (s *sExportTask) Detail(ctx context.Context, id int64) (*model.ExportTaskItem, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var row exportTaskRow
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := exportTaskQuery(ctx, tx, tenantID).Where("t.id", id).Fields(exportTaskFields).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, exportTaskInputError("export.task_not_found")
	}
	if row.CreatedBy != bizctx.UserID(ctx) {
		allowed, err := canAuditExports(ctx)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, exportTaskInputError("export.task_not_found")
		}
	}
	item, err := exportTaskItem(ctx, row)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// BatchCancel 取消本人的导出任务。多条或 pendingOnly 时只取消排队中的任务，单条才可以取消执行中的任务。
func (s *sExportTask) BatchCancel(ctx context.Context, ids []int64, pendingOnly bool) error {
	statuses, rejectKey := []string{"queued"}, "export.cancel_queued_only"
	if len(ids) == 1 && !pendingOnly {
		statuses, rejectKey = append(statuses, "running"), "export.cancel_not_allowed"
	}
	return tenancy.Service().Batch(ctx, ids, func(ctx context.Context, id int64) error {
		return s.cancel(ctx, id, statuses, rejectKey)
	})
}

func (s *sExportTask) cancel(ctx context.Context, id int64, statuses []string, rejectKey string) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: tenantID, CreatedBy: bizctx.UserID(ctx)}).
			WhereIn("status", statuses).Data(do.SysExportTask{Status: "cancelled", Progress: 0,
			FinishedAt: gtime.Now(), UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return exportTaskInputError(rejectKey)
		}
		return nil
	})
}

// Retry 把自己创建的失败任务重新排队。任务按当前登录会话执行：失败可能正是会话变化导致的，
// 沿用创建时的会话版本会每次都失败；同时复核导出权限并清空上次的执行时间。
func (s *sExportTask) Retry(ctx context.Context, id, sessionVersion int64) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var task entity.SysExportTask
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: tenantID, CreatedBy: userID, Status: "failed"}).
			LockUpdate().Scan(&task); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if task.Id == 0 {
			return exportTaskInputError("export.retry_not_allowed")
		}
		permissions, ok := exportTypePermissions[task.ExportType]
		if !ok {
			return exportTaskInputError("export.task_type_invalid")
		}
		allowed, err := canExportResource(ctx, userID, permissions)
		if err != nil {
			return err
		}
		if !allowed {
			return inputerror.New(consts.CodeNoPermission, "export.type_forbidden")
		}
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, userID, sessionVersion); err != nil {
			return err
		}
		envelope, err := decodeExportTaskEnvelope(task.Query)
		if err != nil {
			return exportTaskInputError("export.task_payload_invalid")
		}
		envelope.ActorSessionVersion = sessionVersion
		// 重新排队同样占用导出名额。
		if err := ensureExportTaskCapacityTx(ctx, tx, tenantID, userID); err != nil {
			return err
		}
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: tenantID, Status: "failed"}).Data(do.SysExportTask{Query: gjson.New(envelope), Status: "queued", Progress: 0, RowCount: 0, FileName: "",
			AttachmentId: 0, Error: "", TextParams: i18n.ParamsJSON(nil), QueuedAt: gtime.Now(), UpdatedBy: userID}).Update(); err != nil {
			return err
		}
		// do 结构里的 nil 不会写入，清空上次的执行时间要用普通结构。
		_, err = dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: tenantID}).Data(struct {
			ExpiresAt  any `orm:"expires_at"`
			StartedAt  any `orm:"started_at"`
			FinishedAt any `orm:"finished_at"`
		}{}).Update()
		return err
	})
}

func (s *sExportTask) Download(ctx context.Context, id int64) (*model.ExportTaskDownloadOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var exportType, fileName string
	var artifactFields []string
	var attachmentID int64
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			Query        *gjson.Json `json:"query"`
			Status       string      `json:"status"`
			ExportType   string      `json:"export_type"`
			FileName     string      `json:"file_name"`
			AttachmentId int64       `json:"attachment_id"`
			ExpiresAt    *gtime.Time `json:"expires_at"`
		}
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{Id: id, TenantId: tenantID, CreatedBy: bizctx.UserID(ctx)}).
			Fields("status,export_type,file_name,attachment_id,expires_at,query").Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Status != "succeeded" || row.AttachmentId <= 0 || row.ExpiresAt == nil || row.ExpiresAt.Time.Before(time.Now()) {
			return exportTaskInputError("export.file_unavailable")
		}
		exportType, fileName, attachmentID = row.ExportType, row.FileName, row.AttachmentId
		envelope, err := decodeExportTaskEnvelope(row.Query)
		if err != nil {
			return err
		}
		artifactFields = envelope.FieldRefs
		if len(artifactFields) == 0 {
			for _, column := range systemaccess.ExportFieldColumns[exportType] {
				artifactFields = append(artifactFields, systemaccess.FieldColumnRef(fieldpolicy.ExportResources[exportType], column))
			}
		}
		// 操作人被降权后，保留期内的旧文件可能超出现在能看的数据。
		return ensureExportDataScopeCovers(ctx, exportType, envelope.DataScope)
	})
	if err != nil {
		return nil, err
	}
	permissions, ok := exportTypePermissions[exportType]
	if !ok {
		return nil, exportTaskInputError("export.task_type_invalid")
	}
	allowed, err := canExportResource(ctx, bizctx.UserID(ctx), permissions)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, inputerror.New(consts.CodeNoPermission, "export.data_permission_revoked")
	}
	if err := systemaccess.CheckExportFieldRefs(ctx, artifactFields); err != nil {
		return nil, err
	}
	stream, err := systemattachment.Attachment().OpenForTenant(ctx, tenantID, attachmentID)
	if err != nil {
		return nil, err
	}
	return &model.ExportTaskDownloadOutput{FileName: fileName, Size: stream.Size, Reader: stream.Reader}, nil
}

func decodeExportTaskEnvelope(value *gjson.Json) (exportTaskEnvelope, error) {
	if value == nil {
		return exportTaskEnvelope{}, fmt.Errorf("export task query is missing")
	}
	var envelope exportTaskEnvelope
	if err := gconv.Struct(value.Map(), &envelope); err != nil {
		return envelope, fmt.Errorf("decode export task query: %w", err)
	}
	if envelope.ActorUserId <= 0 || envelope.ActorSessionVersion <= 0 || envelope.Filters == nil {
		return envelope, fmt.Errorf("export task query is invalid")
	}
	return envelope, nil
}

func (s *sExportTask) ProcessQueued(ctx context.Context) error {
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, false)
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

func (s *sExportTask) claimNext(ctx context.Context, tenantID string) (entity.SysExportTask, bool, error) {
	var task entity.SysExportTask
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sExportTask) processClaimed(ctx context.Context, task entity.SysExportTask) error {
	envelope, err := decodeExportTaskEnvelope(task.Query)
	if err != nil {
		return err
	}
	permissions, ok := exportTypePermissions[task.ExportType]
	if !ok {
		return exportTaskInputError("export.type_unsupported")
	}
	workerCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: task.TenantId, UserID: envelope.ActorUserId})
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
	attachmentID, storeErr := systemattachment.Attachment().StoreGeneratedCSV(workerCtx, artifact.Download, artifact.Size, artifact.FileName)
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
	retentionDays := systemconfig.Config().RuntimeIntForTenant(workerCtx, task.TenantId, "export.retentionDays", 7)
	if retentionDays < 1 {
		retentionDays = 1
	}
	if retentionDays > 90 {
		retentionDays = 90
	}
	err = tenancy.Service().WithTenantContext(workerCtx, task.TenantId, func(ctx context.Context, tx gdb.TX) error {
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
	return systemattachment.Attachment().DeleteGeneratedForTenant(cleanupCtx, tenantID, []int64{attachmentID})
}

func (s *sExportTask) failClaimed(ctx context.Context, task entity.SysExportTask, cause error) error {
	reason := exportFailureReason(ctx, task, cause)
	var failed bool
	err := tenancy.Service().WithTenantContext(ctx, task.TenantId, func(ctx context.Context, tx gdb.TX) error {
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
		first, err := systemuser.User().ExportCSVPage(ctx, input, 1)
		if err != nil {
			return nil, err
		}
		if first.Total > maxExportTaskRows {
			return nil, exportTaskInputError("export.too_many_rows")
		}
		input.ExpectedTotal = &first.Total
		download, size, err := systemuser.User().ExportCSV(ctx, input)
		return preparedExportTaskArtifact(download, size, err, first.Total, "users.csv")
	case "member":
		input := memberExportInput(envelope)
		first, err := memberservice.Member().ExportCSVPage(ctx, input, 1)
		if err != nil {
			return nil, err
		}
		if first.Total > maxExportTaskRows {
			return nil, exportTaskInputError("export.too_many_rows")
		}
		input.ExpectedTotal = &first.Total
		download, size, err := memberservice.Member().ExportCSV(ctx, input)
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
			if err := writer.Write([]string{"id", "title", "method", "url", "ip", "user_agent", "status", "duration_ms", "user_id", "username", "created_at"}); err != nil {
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
						item.UserAgent, strconv.Itoa(item.Status), strconv.Itoa(item.Duration), strconv.FormatInt(item.UserId, 10), item.Username, item.CreatedAt.String()}); err != nil {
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

		if err := writer.Write([]string{"id", "username", "ip", "location", "browser", "os", "status", "message", "login_time"}); err != nil {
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
					item.Browser, item.Os, strconv.Itoa(item.Status), item.Msg, item.LoginTime.String()}); err != nil {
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
	ctx, err := systemaccess.PrepareExportReadContext(ctx, "monitor:oper-log", input)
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
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		output, err = systemauditlog.OperLog().ListTx(ctx, tx, tenantID, &bounded)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion)
	})
	return output, err
}

// exportLoginLogPage 与列表接口一样，先按字段权限检查筛选条件，隐藏字段不能用来筛选。
func exportLoginLogPage(ctx context.Context, envelope exportTaskEnvelope, snapshotEnd string, input *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	ctx, err := systemaccess.PrepareExportReadContext(ctx, "monitor:login-log", input)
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
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		output, err = systemauditlog.LoginLog().ListTx(ctx, tx, tenantID, &bounded)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, envelope.ActorUserId, envelope.ActorSessionVersion)
	})
	return output, err
}

// CleanupExpired 清理各租户过期的导出文件和没有导出任务引用的孤儿导出文件；某个文件或租户失败时跳过它继续处理其他的，最后汇总报错。
func (s *sExportTask) CleanupExpired(ctx context.Context) error {
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var errs []error
	for _, scope := range scopes {
		errs = append(errs, s.cleanupExpiredForTenant(ctx, scope.Id))
	}
	return errors.Join(errs...)
}

func (s *sExportTask) cleanupExpiredForTenant(ctx context.Context, tenantID string) error {
	return errors.Join(s.cleanupExpiredArtifactsForTenant(ctx, tenantID), cleanupOrphanGeneratedFilesForTenant(ctx, tenantID))
}

func (s *sExportTask) cleanupExpiredArtifactsForTenant(ctx context.Context, tenantID string) error {
	var errs []error
	for range systemmaintenance.DatabaseMaintenanceMaxBatches {
		var artifacts []systemmaintenance.ExpiredExportTaskArtifact
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			var err error
			artifacts, err = systemmaintenance.ClaimExpiredExportArtifactsTx(ctx, tx, tenantID, systemmaintenance.DatabaseMaintenanceBatchSize)
			return err
		}); err != nil {
			return errors.Join(append(errs, err)...)
		}
		if len(artifacts) == 0 {
			return errors.Join(errs...)
		}
		for _, artifact := range artifacts {
			if err := clearExpiredExportArtifact(ctx, tenantID, artifact); err != nil {
				errs = append(errs, inputerror.Wrap(err, "export.cleanup_expired_failed", i18n.Params{"tenant": tenantID, "task": artifact.Id}))
			}
		}
		if len(artifacts) < systemmaintenance.DatabaseMaintenanceBatchSize {
			return errors.Join(errs...)
		}
	}
	return errors.Join(errs...)
}

// cleanupOrphanGeneratedFilesForTenant 把登记超过 OrphanGeneratedAttachmentMinAge、没有任何导出任务引用的导出文件交给永久删除队列。
// 导出任务回写 attachment_id 之前进程退出、回写失败后删除也失败、租约过期重跑覆盖了 attachment_id 都会留下这种文件。
// 每个文件单独一个事务：某个文件清理失败时跳过它继续处理其他的，最后汇总报错。
func cleanupOrphanGeneratedFilesForTenant(ctx context.Context, tenantID string) error {
	createdBefore := time.Now().Add(-systemmaintenance.OrphanGeneratedAttachmentMinAge)
	var ids []int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		ids, err = systemmaintenance.ListOrphanGeneratedAttachmentsTx(ctx, tx, tenantID, createdBefore, systemmaintenance.DatabaseMaintenanceBatchSize)
		return err
	}); err != nil {
		return inputerror.Wrap(err, "export.cleanup_orphan_list_failed", i18n.Params{"tenant": tenantID})
	}
	var errs []error
	for _, id := range ids {
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			return systemmaintenance.PurgeOrphanGeneratedAttachmentTx(ctx, tx, tenantID, createdBefore, id)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "export.cleanup_orphan_failed", i18n.Params{"tenant": tenantID, "attachment": id}))
		}
	}
	return errors.Join(errs...)
}

// clearExpiredExportArtifact 在同一个事务里删除过期导出的文件（申请永久删除）并清掉导出任务的 attachment_id。分成两个事务时，
// 文件删了而清编号失败或进程退出，导出任务就以强关系指向已删除的文件，直到下一轮重试。
func clearExpiredExportArtifact(ctx context.Context, tenantID string, artifact systemmaintenance.ExpiredExportTaskArtifact) error {
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if artifact.AttachmentId > 0 {
			if err := systemattachment.DeleteAttachmentsTx(ctx, tx, tenantID, systemattachment.SystemAttachmentDeleterID, []int64{artifact.AttachmentId}); err != nil {
				return err
			}
		}
		return systemmaintenance.ClearExpiredExportAttachmentTx(ctx, tx, tenantID, artifact)
	})
}

func ProcessExportTasksCron(ctx context.Context) error {
	return ExportTask().ProcessQueued(ctx)
}

// CleanupOperationsRetentionCron 先清理过期导出文件，再按保留天数清理各租户的运维数据，并按保留数清理配置中心发布记录和发布通知。
// 任一步骤或租户失败都不影响其余步骤和租户，最后汇总报错。
func CleanupOperationsRetentionCron(ctx context.Context) error {
	errs := []error{ExportTask().CleanupExpired(ctx)}
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, false)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, scope := range scopes {
		if err := tenancy.Service().WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			days := func(key string, fallback int) int {
				return systemconfig.RetentionDays(key, systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, scope.Id, key, fallback), fallback)
			}
			var (
				telemetryRetentionDays = days("monitor.telemetryRetentionDays", 30)
				queueRetentionDays     = days("audit.queue.retentionDays", 30)
				instanceRetentionDays  = days("audit.configInstance.retentionDays", 7)
				cronLogRetentionDays   = days("audit.cronLog.retentionDays", 180)
			)
			now := time.Now()
			telemetryCutoff := now.Add(-time.Duration(telemetryRetentionDays) * 24 * time.Hour)
			queueCutoff := now.Add(-time.Duration(queueRetentionDays) * 24 * time.Hour)
			instanceCutoff := now.Add(-time.Duration(instanceRetentionDays) * 24 * time.Hour)
			cronLogCutoff := now.Add(-time.Duration(cronLogRetentionDays) * 24 * time.Hour)
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "monitor_request_bucket", "bucket_at", scope.Id, telemetryCutoff); err != nil {
				return err
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_attachment_delete_queue", "processed_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "monitor_alert_delivery", "updated_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			// 系统任务每天写入上万条日志，每天清一次跟不上写入速度，随每小时的运维清理一起删除。
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_cron_log", "created_at", scope.Id, cronLogCutoff); err != nil {
				return err
			}
			// 已结束且文件已清理的导出任务记录与终态队列同一保留期。
			if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_export_task", "updated_at", scope.Id, queueCutoff); err != nil {
				return err
			}
			return systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "config_instance", "last_seen_at", scope.Id, instanceCutoff)
		}); err != nil {
			errs = append(errs, inputerror.Wrap(err, "export.cleanup_operations_failed", i18n.Params{"tenant": scope.Id}))
		}
	}
	// 发布记录每条带完整快照，按批独立提交，不放进上面每个租户的单个事务。
	errs = append(errs, configcenter.CleanupReleaseHistoryCron(ctx))
	globalRetentionDays := systemconfig.Config().RuntimeIntForTenant(ctx, "default", "monitor.telemetryRetentionDays", 30)
	if globalRetentionDays < 1 {
		globalRetentionDays = 30
	}
	globalCutoff := time.Now().Add(-time.Duration(globalRetentionDays) * 24 * time.Hour)
	errs = append(errs, g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return systemmaintenance.DeleteGlobalRetentionBatchesTx(ctx, tx, "monitor_host_sample", "sampled_at", globalCutoff)
	}))
	return errors.Join(errs...)
}

func (s *sExportTask) BatchRetry(ctx context.Context, ids []int64, sessionVersion int64) error {
	return tenancy.Service().Batch(ctx, ids, func(ctx context.Context, id int64) error { return s.Retry(ctx, id, sessionVersion) })
}
