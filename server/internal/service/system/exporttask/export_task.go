package exporttask

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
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
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemauditlog "vogo/internal/service/system/auditlog"
	configservice "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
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
	// Language 是创建人的界面语言：文件由后台任务生成，执行时没有请求语言。
	Language string `json:"language"`
}

type Service struct {
	attachmentSvc *systemattachment.Service
	configSvc     *configservice.Service
}

func New() *Service {
	return &Service{
		attachmentSvc: systemattachment.Default(),
		configSvc:     configservice.New(),
	}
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
		"login_log": {"alertReason": {}, "username": {}, "ip": {}, "status": {}, "beginTime": {}, "endTime": {}},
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
		case "alertReason":
			reason := gconv.String(value)
			if reason != "" && reason != "device" && reason != "location" && reason != "both" {
				return nil, exportTaskInputError("member.login_result_filter_invalid")
			}
			result[key] = reason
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

// platformExportTypes 是只有平台能导出的列表：对应的页面接口挂了 PlatformOnly，导出读的是全部租户的公共表。
// 这些权限码目前只在平台专属菜单里，租户拿不到；这里再按操作人所在租户兜一层，不只靠菜单不授出。
var platformExportTypes = map[string]bool{
	"tenant": true, "tenant_package": true, "order": true, "payment": true, "refund": true, "invoice": true, "contract": true,
}

// ensureExportTenantAllowed 拒绝非平台租户导出平台专属的列表。
func ensureExportTenantAllowed(tenantID, exportType string) error {
	if platformExportTypes[exportType] && tenantID != consts.DefaultTenantId {
		return inputerror.New(consts.CodeNoPermission, "export.type_forbidden")
	}
	return nil
}

func (s *Service) prepare(ctx context.Context, input *model.ExportTaskCreateInput) (exportTaskEnvelope, error) {
	input.ExportType = strings.ToLower(strings.TrimSpace(input.ExportType))
	permissions, ok := exportTypePermissions[input.ExportType]
	if !ok {
		return exportTaskEnvelope{}, exportTaskInputError("export.type_unsupported")
	}
	if err := ensureExportTenantAllowed(bizctx.TenantID(ctx), input.ExportType); err != nil {
		return exportTaskEnvelope{}, err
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
	return exportTaskEnvelope{ActorUserId: input.ActorUserId, ActorSessionVersion: input.ActorSessionVersion, Filters: filters, SortBy: by, SortDirection: direction,
		Language: string(i18n.FromContext(ctx))}, nil
}

func (s *Service) Create(ctx context.Context, input *model.ExportTaskCreateInput) (int64, error) {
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
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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

func (s *Service) List(ctx context.Context, input *model.ExportTaskListInput) (*model.ExportTaskListOutput, error) {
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
	// 页面列表：总数先数到 pgmodel.ListTotalCap 条，真实总数由页面再请求一次，「全部导出」不把整个租户的导出任务数一遍。
	ctx = pgmodel.WithCappedListTotal(ctx)
	output := &model.ExportTaskListOutput{Items: []model.ExportTaskItem{}}
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
		page, err := pgmodel.LargePage(query, "t.id", listfilter.Order(ctx, "exportTask", "t.", "t.created_at DESC, t.id DESC"), pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: totalCapped})
		if err != nil {
			return err
		}
		if err = page.Fields(exportTaskFields).Scan(&rows); err != nil {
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
func (s *Service) Detail(ctx context.Context, id int64) (*model.ExportTaskItem, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var row exportTaskRow
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
func (s *Service) BatchCancel(ctx context.Context, ids []int64, pendingOnly bool) error {
	statuses, rejectKey := []string{"queued"}, "export.cancel_queued_only"
	if len(ids) == 1 && !pendingOnly {
		statuses, rejectKey = append(statuses, "running"), "export.cancel_not_allowed"
	}
	return tenancy.Batch(ctx, ids, func(ctx context.Context, id int64) error {
		return s.cancel(ctx, id, statuses, rejectKey)
	})
}

func (s *Service) cancel(ctx context.Context, id int64, statuses []string, rejectKey string) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
func (s *Service) Retry(ctx context.Context, id, sessionVersion int64) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
		if err := ensureExportTenantAllowed(bizctx.TenantID(ctx), task.ExportType); err != nil {
			return err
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
		if task.ExportType == "login_log" {
			if _, err := systemaccess.PrepareExportReadContext(ctx, "security:login-log", envelope.Filters); err != nil {
				return err
			}
		}
		envelope.ActorSessionVersion, envelope.Language = sessionVersion, string(i18n.FromContext(ctx))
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

func (s *Service) Download(ctx context.Context, id int64) (*model.ExportTaskDownloadOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	var exportType, fileName string
	var artifactFields []string
	var attachmentID int64
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
	if err := ensureExportTenantAllowed(bizctx.TenantID(ctx), exportType); err != nil {
		return nil, err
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
	stream, err := s.attachmentSvc.OpenForTenant(ctx, tenantID, attachmentID)
	if err != nil {
		return nil, err
	}
	return &model.ExportTaskDownloadOutput{FileName: fileName, Size: stream.Size, Reader: stream.Reader}, nil
}

func decodeExportTaskEnvelope(value *gjson.Json) (exportTaskEnvelope, error) {
	if value == nil {
		return exportTaskEnvelope{}, gerror.New("export task query is missing")
	}
	var envelope exportTaskEnvelope
	if err := gconv.Struct(value.Map(), &envelope); err != nil {
		return envelope, gerror.Wrap(err, "decode export task query")
	}
	if envelope.ActorUserId <= 0 || envelope.ActorSessionVersion <= 0 || envelope.Filters == nil {
		return envelope, gerror.New("export task query is invalid")
	}
	return envelope, nil
}

func (s *Service) BatchRetry(ctx context.Context, ids []int64, sessionVersion int64) error {
	return tenancy.Batch(ctx, ids, func(ctx context.Context, id int64) error { return s.Retry(ctx, id, sessionVersion) })
}
