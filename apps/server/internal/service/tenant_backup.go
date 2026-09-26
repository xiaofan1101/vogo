package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/agentsecret"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

type sTenantBackup struct{ start sync.Once }

type tenantBackupSnapshot struct {
	TenantId     string                     `json:"tenantId"`
	CreatedAt    string                     `json:"createdAt"`
	PublicTables map[string]json.RawMessage `json:"publicTables"`
	TenantTables map[string]json.RawMessage `json:"tenantTables"`
}

type restoredTenantMetadata struct {
	Raw        json.RawMessage
	SchemaMode string
	SchemaName string
}

type tenantRestoreRewriter struct {
	oldTenantId        string
	newTenantId        string
	nextId             func() int64
	idMaps             map[string]map[string]interface{}
	jobPayloadKey      []byte
	agentSecretKeyring agentsecret.Keyring
}

type tenantBackupStorageResult struct {
	Driver    string
	ObjectKey string
	Url       string
}

type tenantBackupTransferRecord struct {
	TenantId string `json:"tenant_id"`
	Status   string `json:"status"`
	Driver   string `json:"driver"`
	Path     string `json:"path"`
	Url      string `json:"url"`
}

type tenantBackupExportOptions struct {
	tenantId   string
	remark     string
	backupType string
	createdBy  int64
}

type tenantBackupExportJob struct {
	id       string
	tenantId string
	path     string
	driver   string
	kind     string
	attempt  int
	lease    string
}

var tenantBackupService = &sTenantBackup{}

func TenantBackup() *sTenantBackup {
	return tenantBackupService
}

var tenantBackupPublicArrayTables = []string{
	"tenant_quota",
	"tenant_renewal_record",
	"tenant_subscription",
	"tenant_order",
	"tenant_payment",
	"tenant_refund",
	"tenant_payment_reconcile",
	"tenant_invoice",
	"tenant_contract",
}

var tenantRestoreReferenceColumns = map[string]map[string]string{
	"admin_identity_source":     {"root_dept_id": "admin_dept"},
	"admin_external_identity":   {"source_id": "admin_identity_source", "user_id": "admin_user", "employee_id": "admin_employee"},
	"admin_employee":            {"user_id": "admin_user", "primary_identity_id": "admin_external_identity", "primary_dept_id": "admin_dept", "merged_into_id": "admin_employee"},
	"admin_employee_department": {"employee_id": "admin_employee", "identity_id": "admin_external_identity", "dept_id": "admin_dept"},
	"admin_identity_org_unit":   {"source_id": "admin_identity_source", "dept_id": "admin_dept"},
	"admin_identity_mapping":    {"source_id": "admin_identity_source", "role_id": "admin_role"},
	"admin_identity_role_grant": {"source_id": "admin_identity_source", "identity_id": "admin_external_identity", "mapping_id": "admin_identity_mapping", "user_id": "admin_user", "role_id": "admin_role"},
	"admin_identity_sync_run":   {"source_id": "admin_identity_source"},
	"admin_identity_sync_item":  {"run_id": "admin_identity_sync_run"},
	"admin_identity_ticket":     {"source_id": "admin_identity_source"},
	"flow_definition":           {"published_version_id": "flow_version"},
	"flow_version":              {"definition_id": "flow_definition"},
	"flow_definition_role":      {"definition_id": "flow_definition", "role_id": "admin_role"},
	"flow_instance":             {"definition_id": "flow_definition", "version_id": "flow_version", "initiator_id": "admin_user", "dept_id": "admin_dept"},
	"flow_task":                 {"instance_id": "flow_instance", "assignee_id": "admin_user", "original_user_id": "admin_user"},
	"flow_event":                {"instance_id": "flow_instance", "task_id": "flow_task", "actor_id": "admin_user"},
	"flow_delegation":           {"user_id": "admin_user", "delegate_id": "admin_user"},
	"open_api_registration":     {"group_id": "open_api_group", "config_app_id": "config_app", "config_environment_id": "config_environment", "job_id": "job_definition"},
	"notification_delivery":     {"notice_id": "admin_notice", "user_id": "admin_user"},
	"open_api_token":            {"role_id": "admin_role", "config_app_id": "config_app", "config_environment_id": "config_environment", "job_id": "job_definition"},
	"sys_dict_data":             {"delete_parent_id": "sys_dict_type"},
	"cms_block":                 {"delete_parent_id": "cms_page"},
	"admin_user": {
		"identity_source_id": "admin_identity_source",
		"dept_id":            "admin_dept",
	},
	"admin_user_role": {
		"role_id": "admin_role",
		"user_id": "admin_user",
	},
	"admin_user_data_scope": {
		"user_id": "admin_user",
		"dept_id": "admin_dept",
	},
	"admin_notice_recipient": {
		"notice_id": "admin_notice",
		"user_id":   "admin_user",
	},
	"admin_menu": {
		"pid": "admin_menu",
	},
	"admin_role_menu": {
		"menu_id": "admin_menu",
		"role_id": "admin_role",
	},
	"admin_dept": {
		"identity_source_id": "admin_identity_source",
		"pid":                "admin_dept",
	},
	"admin_role_dept": {
		"role_id": "admin_role",
		"dept_id": "admin_dept",
	},
	"cms_category": {
		"pid": "cms_category",
	},
	"cms_article": {
		"category_id": "cms_category",
	},
	"sys_attachment_delete_queue": {
		"attachment_id": "sys_attachment",
	},
	"sys_export_task": {
		"attachment_id": "sys_attachment",
	},
	"tenant_member": {
		"level_id":             "tenant_member_level",
		"group_id":             "tenant_member_group",
		"avatar_attachment_id": "sys_attachment",
	},
	"tenant_member_points_log": {
		"member_id": "tenant_member",
	},
	"tenant_member_login_log": {
		"member_id": "tenant_member",
	},
	"tenant_member_menu": {
		"pid": "tenant_member_menu",
	},
	"tenant_member_group_menu": {
		"group_id": "tenant_member_group",
		"menu_id":  "tenant_member_menu",
	},
	"tenant_member_balance_log": {
		"member_id": "tenant_member",
	},
	"tenant_member_checkin": {
		"member_id": "tenant_member",
	},
	"tenant_member_notice_recipient": {
		"notice_id": "tenant_member_notice",
		"member_id": "tenant_member",
	},
	"monitor_alert_incident": {
		"rule_id": "monitor_alert_rule",
	},
	"monitor_alert_delivery": {
		"incident_id": "monitor_alert_incident",
	},
	"sms_send_log": {
		"template_id": "sms_template",
	},
	"config_environment": {
		"app_id": "config_app",
	},
	"config_cluster": {
		"environment_id": "config_environment",
	},
	"config_namespace": {
		"app_id":                  "config_app",
		"cluster_id":              "config_cluster",
		"current_release_id":      "config_release",
		"current_gray_release_id": "config_release",
	},
	"config_namespace_link": {
		"target_cluster_id":   "config_cluster",
		"source_namespace_id": "config_namespace",
	},
	"config_item": {
		"namespace_id": "config_namespace",
	},
	"config_release": {
		"namespace_id":    "config_namespace",
		"base_release_id": "config_release",
	},
	"config_release_message": {
		"app_id":         "config_app",
		"environment_id": "config_environment",
		"cluster_id":     "config_cluster",
		"namespace_id":   "config_namespace",
		"release_id":     "config_release",
	},
	"config_instance": {
		"app_id":         "config_app",
		"environment_id": "config_environment",
	},
	"tenant_payment": {
		"order_id": "tenant_order",
	},
	"tenant_invoice": {
		"order_id": "tenant_order",
	},
	"tenant_refund": {
		"order_id": "tenant_order",
	},
	"tenant_payment_reconcile": {
		"order_id":   "tenant_order",
		"payment_id": "tenant_payment",
	},
	"tenant_contract": {
		"order_id": "tenant_order",
	},
	"agent_configuration": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_enrollment_ticket": {
		"runtime_environment_id": "agent_runtime_environment",
		"configuration_id":       "agent_configuration",
	},
	"agent_node": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_certificate_authority": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_node_certificate": {
		"runtime_environment_id":   "agent_runtime_environment",
		"node_id":                  "agent_node",
		"certificate_authority_id": "agent_certificate_authority",
	},
	"agent_diagnostic_sample": {
		"runtime_environment_id": "agent_runtime_environment",
		"node_id":                "agent_node",
	},
	"job_definition": {
		"runtime_environment_id": "agent_runtime_environment",
		"dept_id":                "admin_dept",
	},
	"job_dependency": {
		"parent_job_id": "job_definition",
		"child_job_id":  "job_definition",
	},
	"job_execution": {
		"job_id":                 "job_definition",
		"runtime_environment_id": "agent_runtime_environment",
		"parent_execution_id":    "job_execution",
	},
	"job_execution_shard": {
		"execution_id":       "job_execution",
		"preferred_agent_id": "agent_node",
		"assigned_agent_id":  "agent_node",
	},
	"job_execution_attempt": {
		"execution_id": "job_execution",
		"shard_id":     "job_execution_shard",
		"agent_id":     "agent_node",
		"retry_of":     "job_execution_attempt",
	},
	"job_log_chunk": {
		"execution_id": "job_execution",
		"shard_id":     "job_execution_shard",
		"attempt_id":   "job_execution_attempt",
	},
	"job_alert_rule": {
		"job_id": "job_definition",
	},
	"job_alert_event": {
		"rule_id":      "job_alert_rule",
		"job_id":       "job_definition",
		"execution_id": "job_execution",
	},
}

type tenantRestoreNaturalReference struct {
	ParentTable  string
	ParentColumn string
}

var tenantRestoreNaturalReferenceColumns = map[string]map[string]tenantRestoreNaturalReference{
	"sys_dict_data": {"dict_type": {ParentTable: "sys_dict_type", ParentColumn: "type"}},
	"cms_block": {
		"page_slug": {ParentTable: "cms_page", ParentColumn: "slug"},
	},
}

func tenantBackupFileName(tenantId, backupId string, now time.Time) (string, error) {
	if err := validateTenantId(tenantId); err != nil {
		return "", err
	}
	if parsed, err := strconv.ParseInt(strings.TrimSpace(backupId), 10, 64); err != nil || parsed <= 0 {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份任务ID无效")
	}
	return fmt.Sprintf("%s-%s-%s.json", tenantId, now.UTC().Format("20060102150405"), backupId), nil
}

func tenantBackupPath(root, tenantId, backupId string, now time.Time) (string, error) {
	name, err := tenantBackupFileName(tenantId, backupId, now)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, tenantId, name), nil
}

func tenantBackupObjectKey(tenantId, localPath string) (string, error) {
	if err := validateTenantId(tenantId); err != nil {
		return "", err
	}
	name := strings.TrimSpace(filepath.Base(localPath))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份文件名无效")
	}
	return "tenant-backups/" + tenantId + "/" + name, nil
}

func validateTenantBackupDownloadPath(root, path string) (string, error) {
	root = strings.TrimSpace(root)
	path = strings.TrimSpace(path)
	if root == "" || path == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份文件路径无效")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无权下载该备份文件")
	}
	return absPath, nil
}

func tenantBackupStorageDriver(ctx context.Context) string {
	driver := strings.ToLower(strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.backup.driver", "local").String()))
	if driver == "" {
		return "local"
	}
	return driver
}

func tenantBackupStorageConfig(ctx context.Context, driver, key, fallback string) string {
	return strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.backup."+driver+"."+key, fallback).String())
}

func (s *sTenantBackup) List(ctx context.Context, req *model.TenantBackupListInput) (*model.TenantBackupListOutput, error) {
	filters, err := listfilter.Prepare(ctx, nil, tenantIdFromContext(ctx), "tenantBackup", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.TenantBackupRecord.Ctx(ctx)
		if req.TenantId != "" {
			model = model.Where("tenant_id", req.TenantId)
		}
		if req.Status != "" {
			model = model.Where("status", req.Status)
		}
		if req.Type != "" {
			model = model.Where("type", req.Type)
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var items []model.TenantBackupItem
	if err = buildModel().
		Fields(`id, tenant_id, type, status, driver, path, url, size, error, remark, created_by, attempts,
		        COALESCE(to_char(started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS started_at,
		        COALESCE(to_char(finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS finished_at,
		        CASE WHEN status='queued' THEN COALESCE(to_char(next_attempt_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') ELSE '' END AS next_attempt_at,
		        COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		Order("created_at DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.TenantBackupItem{}
	}
	return &model.TenantBackupListOutput{Items: items, Total: total}, nil
}

func (s *sTenantBackup) Export(ctx context.Context, req *model.TenantBackupExportInput) (*model.TenantBackupExportOutput, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return nil, err
	}
	if err := ensureBackupFieldAccess(ctx, false); err != nil {
		return nil, err
	}
	job, err := s.createExportJob(ctx, tenantBackupExportOptions{
		tenantId: req.TenantId, remark: req.Remark, backupType: "manual", createdBy: ctxUserId(ctx),
	})
	if err != nil {
		return nil, err
	}

	_ = Audit().RecordPlatform(ctx, "tenant_backup", "export", req.TenantId, nil, map[string]interface{}{"backupId": job.id, "path": job.path})
	return &model.TenantBackupExportOutput{Id: job.id, Path: job.path, Size: 0, Status: "queued"}, nil
}

func (s *sTenantBackup) ExportArchive(ctx context.Context, tenantId, remark string) (*model.TenantBackupExportOutput, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return nil, err
	}
	job, err := s.createExportJob(ctx, tenantBackupExportOptions{
		tenantId: tenantId, remark: remark, backupType: "archive", createdBy: ctxUserId(ctx),
	})
	if err != nil {
		return nil, err
	}
	job, err = s.claimExportJob(ctx, job.id, job.tenantId)
	if err != nil {
		return nil, err
	}
	size, err := s.executeExportJob(ctx, job)
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "archive", tenantId, nil, map[string]interface{}{"backupId": job.id, "path": job.path})
	return &model.TenantBackupExportOutput{Id: job.id, Path: job.path, Size: size, Status: "success"}, nil
}

func (s *sTenantBackup) createExportJob(ctx context.Context, options tenantBackupExportOptions) (tenantBackupExportJob, error) {
	if err := validateTenantId(options.tenantId); err != nil {
		return tenantBackupExportJob{}, err
	}
	now := time.Now().UTC()
	backupId := fmt.Sprintf("%d", utility.GenID())
	root := g.Cfg().MustGet(ctx, "tenant.backup.path", "./storage/backups").String()
	path, err := tenantBackupPath(root, options.tenantId, backupId, now)
	if err != nil {
		return tenantBackupExportJob{}, err
	}
	job := tenantBackupExportJob{id: backupId, tenantId: options.tenantId, path: path, driver: tenantBackupStorageDriver(ctx), kind: options.backupType}
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		_, err := dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Data(do.TenantBackupRecord{
			Id: job.id, TenantId: job.tenantId, Type: options.backupType, Status: "queued",
			Driver: job.driver, Path: job.path, Remark: options.remark, CreatedBy: options.createdBy,
		}).Insert()
		return err
	})
	if err != nil {
		return tenantBackupExportJob{}, err
	}
	return job, nil
}

func (s *sTenantBackup) Restore(ctx context.Context, req *model.TenantBackupRestoreInput) (*model.TenantBackupRestoreOutput, error) {
	if err := ensureBackupFieldAccess(ctx, true); err != nil {
		return nil, err
	}
	record, err := loadTenantBackupRecordInShortTransaction(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份不存在或未成功完成")
	}
	targetTenantId := strings.TrimSpace(req.TenantId)
	if targetTenantId == "" {
		targetTenantId = record.TenantId
	}
	if err := validateTenantId(targetTenantId); err != nil {
		return nil, err
	}
	if err := s.restoreFromPath(ctx, record.Path, record.TenantId, targetTenantId, req.Name); err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "restore", targetTenantId, nil, map[string]interface{}{"backupId": req.Id})
	return &model.TenantBackupRestoreOutput{TenantId: targetTenantId}, nil
}

func (s *sTenantBackup) Download(ctx context.Context, id string) (model.TenantBackupDownloadOutput, error) {
	if err := ensureBackupFieldAccess(ctx, false); err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	record, err := loadTenantBackupRecordInShortTransaction(ctx, id)
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	if record.Path == "" {
		return model.TenantBackupDownloadOutput{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份不存在")
	}
	if record.Status != "success" {
		return model.TenantBackupDownloadOutput{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份未成功完成，不能下载")
	}
	fileName := filepath.Base(record.Path)
	if strings.TrimSpace(record.Url) != "" && strings.ToLower(strings.TrimSpace(record.Driver)) != "local" {
		_ = Audit().RecordPlatform(ctx, "tenant_backup", "download", record.TenantId, nil, map[string]interface{}{"backupId": id})
		return model.TenantBackupDownloadOutput{Url: record.Url, FileName: fileName}, nil
	}
	root := g.Cfg().MustGet(ctx, "tenant.backup.path", "./storage/backups").String()
	path, err := validateTenantBackupDownloadPath(root, record.Path)
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	if !gfile.Exists(path) {
		return model.TenantBackupDownloadOutput{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份文件不存在")
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "download", record.TenantId, nil, map[string]interface{}{"backupId": id})
	return model.TenantBackupDownloadOutput{Path: path, FileName: fileName}, nil
}

func loadTenantBackupRecordInShortTransaction(ctx context.Context, id string) (record tenantBackupTransferRecord, err error) {
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("tenant_id, status, driver, path, url").
			Where(do.TenantBackupRecord{Id: id}).
			Scan(&record); err != nil && !isNoRowsError(err) {
			return err
		}
		return nil
	})
	return record, err
}

func (s *sTenantBackup) exportToPath(ctx context.Context, tenantId, path string, now time.Time) (int64, error) {
	var snapshot tenantBackupSnapshot
	// A single database snapshot and explicit tenant RLS context are required even
	// when a background worker has no authenticated HTTP request context.
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew, Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx gdb.TX) error {
		var scope tenantScope
		if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,schema_mode,schema_name").
			Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").Scan(&scope); err != nil && !isNoRowsError(err) {
			return err
		}
		if scope.Id == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户不存在")
		}
		schema, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
		if err != nil {
			return err
		}
		if err := setTenantScopeTx(ctx, tx, tenantId, schema); err != nil {
			return err
		}
		snapshot, err = collectTenantBackupSnapshot(tx, tenantId, schema, now)
		return err
	})
	if err != nil {
		return 0, err
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return 0, err
	}
	return writeTenantBackupFile(ctx, path, raw)
}

func collectTenantBackupSnapshot(tx gdb.TX, tenantId, schema string, now time.Time) (tenantBackupSnapshot, error) {
	snapshot := tenantBackupSnapshot{
		TenantId:     tenantId,
		CreatedAt:    now.Format(time.RFC3339),
		PublicTables: map[string]json.RawMessage{},
		TenantTables: map[string]json.RawMessage{},
	}

	tenantJSON, err := queryJSON(tx, `
		SELECT COALESCE(row_to_json(t), '{}'::json)::text
		  FROM (SELECT * FROM public.tenant WHERE id = $1) t
	`, tenantId)
	if err != nil {
		return snapshot, err
	}
	if tenantJSON == "{}" {
		return snapshot, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户不存在")
	}
	snapshot.PublicTables["tenant"] = json.RawMessage(tenantJSON)

	for _, table := range tenantBackupPublicArrayTables {
		data, err := queryJSON(tx, fmt.Sprintf(`
			SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json)::text
			  FROM (SELECT * FROM public.%s WHERE tenant_id = $1) t
		`, table), tenantId)
		if err != nil {
			return snapshot, err
		}
		snapshot.PublicTables[table] = json.RawMessage(data)
	}

	for _, table := range tenantScopedTableNames() {
		qualified, err := tenantQualifiedTable(schema, table)
		if err != nil {
			return snapshot, err
		}
		data, err := queryJSON(tx, fmt.Sprintf(`
			SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json)::text
			  FROM (SELECT * FROM %s WHERE tenant_id = $1) t
		`, qualified), tenantId)
		if err != nil {
			return snapshot, err
		}
		snapshot.TenantTables[table] = json.RawMessage(data)
	}

	return snapshot, nil
}

func syncTenantBackupObject(ctx context.Context, tenantId, localPath, driver string) (tenantBackupStorageResult, error) {
	if driver == "" || driver == "local" {
		return tenantBackupStorageResult{Driver: "local", ObjectKey: localPath}, nil
	}
	switch driver {
	case "s3", "minio":
		return putTenantBackupS3Object(ctx, driver, tenantId, localPath)
	case "oss":
		return putTenantBackupOssObject(ctx, tenantId, localPath)
	default:
		return tenantBackupStorageResult{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的备份存储驱动")
	}
}

func putTenantBackupS3Object(ctx context.Context, driver, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, err := os.ReadFile(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	endpoint := strings.TrimRight(tenantBackupStorageConfig(ctx, driver, "endpoint", ""), "/")
	bucket := tenantBackupStorageConfig(ctx, driver, "bucket", "")
	region := tenantBackupStorageConfig(ctx, driver, "region", "us-east-1")
	accessKey := tenantBackupStorageConfig(ctx, driver, "accessKey", "")
	secretKey := tenantBackupStorageConfig(ctx, driver, "secretKey", "")
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return tenantBackupStorageResult{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份对象存储配置不完整")
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(body))
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	signS3Request(httpReq, body, region, accessKey, secretKey, time.Now().UTC())
	client, err := attachmentOutboundHTTPClient(ctx)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return tenantBackupStorageResult{}, fmt.Errorf("备份对象存储同步失败: %s", resp.Status)
	}
	return tenantBackupStorageResult{
		Driver:    driver,
		ObjectKey: key,
		Url:       objectStoragePublicURL(tenantBackupStorageConfig(ctx, driver, "publicBaseUrl", ""), key),
	}, nil
}

func putTenantBackupOssObject(ctx context.Context, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, err := os.ReadFile(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	endpoint := strings.TrimRight(tenantBackupStorageConfig(ctx, "oss", "endpoint", ""), "/")
	bucket := tenantBackupStorageConfig(ctx, "oss", "bucket", "")
	accessKey := tenantBackupStorageConfig(ctx, "oss", "accessKey", "")
	secretKey := tenantBackupStorageConfig(ctx, "oss", "secretKey", "")
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return tenantBackupStorageResult{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份 OSS 配置不完整")
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(body))
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	signOssRequest(httpReq, bucket, key, "application/json", date, accessKey, secretKey)
	client, err := attachmentOutboundHTTPClient(ctx)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return tenantBackupStorageResult{}, fmt.Errorf("备份 OSS 同步失败: %s", resp.Status)
	}
	return tenantBackupStorageResult{
		Driver:    "oss",
		ObjectKey: key,
		Url:       objectStoragePublicURL(tenantBackupStorageConfig(ctx, "oss", "publicBaseUrl", ""), key),
	}, nil
}

func (s *sTenantBackup) restoreFromPath(ctx context.Context, path, sourceTenantId, targetTenantId, targetName string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var snapshot tenantBackupSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	if snapshot.TenantId != sourceTenantId {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份租户与来源租户不一致")
	}
	if err = validateEmployeeRestoreLinks(snapshot.TenantTables); err != nil {
		return err
	}
	if err = validateTenantRestoreNaturalReferences(snapshot.TenantTables); err != nil {
		return err
	}

	metadata, err := buildRestoredTenantMetadata(sourceTenantId, targetTenantId, targetName, snapshot.PublicTables["tenant"])
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(metadata.SchemaMode, metadata.SchemaName)
	if err != nil {
		return err
	}

	if err := prepareMemberAuthRestore(snapshot.TenantTables); err != nil {
		return err
	}
	publicTables := snapshot.PublicTables
	tenantTables := snapshot.TenantTables
	if sourceTenantId != targetTenantId {
		rewriter := newTenantRestoreRewriter(sourceTenantId, targetTenantId, utility.GenID)
		rewriter.jobPayloadKey, err = jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		rewriter.agentSecretKeyring, err = agentsecret.ResolveKeyring(ctx)
		if err != nil {
			return err
		}
		publicTables, err = rewriter.rewriteTableSet(snapshot.PublicTables, tenantBackupPublicArrayTables)
		if err != nil {
			return err
		}
		tenantTables, err = rewriter.rewriteTableSet(snapshot.TenantTables, tenantScopedTableNames())
		if err != nil {
			return err
		}
	}

	if err := prepareFlowRestore(tenantTables); err != nil {
		return err
	}
	if err := prepareIdentityRestore(tenantTables); err != nil {
		return err
	}
	if err := prepareNotificationRestore(tenantTables); err != nil {
		return err
	}
	if err := prepareManagedAPIRestore(tenantTables); err != nil {
		return err
	}

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := restoreTenantMetadataTx(ctx, tx, sourceTenantId, targetTenantId, metadata.Raw); err != nil {
			return err
		}
		if sourceTenantId != targetTenantId && schemaName != "shared" {
			if err := Tenant().initIsolatedSchemaTx(ctx, tx, schemaName); err != nil {
				return err
			}
			if err := TenantMigration().RecordInitialVersionTx(ctx, tx, targetTenantId, schemaName); err != nil {
				return err
			}
		}

		for _, table := range tenantBackupPublicArrayTables {
			rawRows, ok := publicTables[table]
			if !ok {
				continue
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM public.%s WHERE tenant_id = $1", table), targetTenantId); err != nil {
				return err
			}
			if string(rawRows) == "[]" {
				continue
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
				INSERT INTO public.%s
				SELECT * FROM jsonb_populate_recordset(NULL::public.%s, $1::jsonb)
			`, table, table), string(rawRows)); err != nil {
				return err
			}
		}

		if err := setTenantScopeTx(ctx, tx, targetTenantId, schemaName); err != nil {
			return err
		}
		for _, table := range tenantScopedTableNames() {
			rawRows, ok := tenantTables[table]
			if !ok {
				continue
			}
			qualified, err := tenantQualifiedTable(schemaName, table)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1", qualified), targetTenantId); err != nil {
				return err
			}
			if string(rawRows) == "[]" {
				continue
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
				INSERT INTO %s
				SELECT * FROM jsonb_populate_recordset(NULL::%s, $1::jsonb)
			`, qualified, qualified), string(rawRows)); err != nil {
				return err
			}
		}
		return restoreManagedAPILocatorsTx(ctx, tx, targetTenantId, tenantTables)
	})
}

func validateTenantRestoreNaturalReferences(tables map[string]json.RawMessage) error {
	rowsByTable := make(map[string][]map[string]interface{})
	loadRows := func(table string) ([]map[string]interface{}, error) {
		if rows, ok := rowsByTable[table]; ok {
			return rows, nil
		}
		raw := tables[table]
		if len(raw) == 0 {
			rowsByTable[table] = []map[string]interface{}{}
			return rowsByTable[table], nil
		}
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return nil, fmt.Errorf("decode restore %s rows: %w", table, err)
		}
		rowsByTable[table] = rows
		return rows, nil
	}
	for childTable, columns := range tenantRestoreNaturalReferenceColumns {
		children, err := loadRows(childTable)
		if err != nil {
			return err
		}
		for childColumn, relation := range columns {
			parents, err := loadRows(relation.ParentTable)
			if err != nil {
				return err
			}
			parentValues := make(map[string]struct{}, len(parents))
			for _, parent := range parents {
				if stringFromJSON(parent["deleted_at"]) != "" {
					continue
				}
				if value := stringFromJSON(parent[relation.ParentColumn]); value != "" {
					parentValues[value] = struct{}{}
				}
			}
			for _, child := range children {
				if stringFromJSON(child["deleted_at"]) != "" {
					continue
				}
				value := stringFromJSON(child[childColumn])
				if value == "" {
					return fmt.Errorf("restore %s.%s is empty", childTable, childColumn)
				}
				if _, ok := parentValues[value]; !ok {
					return fmt.Errorf("restore %s.%s references missing %s.%s row %v", childTable, childColumn, relation.ParentTable, relation.ParentColumn, value)
				}
			}
		}
	}
	return nil
}

func restoreTenantMetadataTx(ctx context.Context, tx gdb.TX, sourceTenantId, targetTenantId string, rawTenant json.RawMessage) error {
	if len(rawTenant) == 0 || string(rawTenant) == "{}" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份缺少租户元数据")
	}
	var existing struct {
		Id            string `json:"id"`
		ArchiveStatus string `json:"archive_status"`
	}
	if err := tx.Ctx(ctx).Raw(`
		SELECT id,archive_status FROM public.tenant WHERE id=$1 FOR UPDATE
	`, targetTenantId).Scan(&existing); err != nil && !isNoRowsError(err) {
		return err
	}
	if sourceTenantId != targetTenantId && existing.Id != "" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "目标租户已存在")
	}
	if existing.Id == "" {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant
			SELECT * FROM jsonb_populate_record(NULL::public.tenant, $1::jsonb)
		`, string(rawTenant))
		return err
	}
	if existing.ArchiveStatus == "purging" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户正在执行到期清理，不能并发恢复")
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE public.tenant
		   SET deleted_by = NULL,
		       deleted_at = NULL,
		       archive_status = 'active',
		       archived_at = NULL,
		       purge_after = NULL,
		       updated_at = NOW()
		 WHERE id = $1
	`, targetTenantId)
	return err
}

func buildRestoredTenantMetadata(sourceTenantId, targetTenantId, targetName string, rawTenant json.RawMessage) (restoredTenantMetadata, error) {
	if len(rawTenant) == 0 || string(rawTenant) == "{}" {
		return restoredTenantMetadata{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份缺少租户元数据")
	}
	var row map[string]interface{}
	if err := json.Unmarshal(rawTenant, &row); err != nil {
		return restoredTenantMetadata{}, err
	}

	schemaMode := normalizeTenantSchemaMode(stringFromJSON(row["schema_mode"]))
	schemaName := stringFromJSON(row["schema_name"])
	if schemaMode == "shared" || schemaName == "" {
		schemaName = "shared"
	}

	if sourceTenantId != targetTenantId {
		row["id"] = targetTenantId
		if name := strings.TrimSpace(targetName); name != "" {
			row["name"] = name
		} else if oldName := strings.TrimSpace(stringFromJSON(row["name"])); oldName != "" {
			row["name"] = oldName + "（恢复）"
		} else {
			row["name"] = targetTenantId
		}
		if schemaMode == "isolated" {
			schemaName = "tenant_" + targetTenantId
		} else {
			schemaMode = "shared"
			schemaName = "shared"
		}
		row["domain"] = ""
	}

	row["schema_mode"] = schemaMode
	row["schema_name"] = schemaName
	row["deleted_by"] = nil
	row["deleted_at"] = nil
	row["archive_status"] = "active"
	row["archived_at"] = nil
	row["purge_after"] = nil
	row["updated_at"] = time.Now().UTC().Format(time.RFC3339)

	if _, err := resolveTenantDataSchema(schemaMode, schemaName); err != nil {
		return restoredTenantMetadata{}, err
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return restoredTenantMetadata{}, err
	}
	return restoredTenantMetadata{Raw: raw, SchemaMode: schemaMode, SchemaName: schemaName}, nil
}

func newTenantRestoreRewriter(oldTenantId, newTenantId string, nextId func() int64) *tenantRestoreRewriter {
	return &tenantRestoreRewriter{
		oldTenantId: oldTenantId,
		newTenantId: newTenantId,
		nextId:      nextId,
		idMaps:      map[string]map[string]interface{}{},
	}
}

func (r *tenantRestoreRewriter) rewriteTableSet(tables map[string]json.RawMessage, order []string) (map[string]json.RawMessage, error) {
	rowsByTable := map[string][]map[string]interface{}{}
	for _, table := range order {
		rawRows, ok := tables[table]
		if !ok {
			continue
		}
		rows, err := decodeRestoreRows(rawRows)
		if err != nil {
			return nil, err
		}
		rowsByTable[table] = rows
		if err = r.decryptSourceSensitivePayloads(table, rows); err != nil {
			return nil, err
		}
		r.registerRows(table, rows)
	}

	result := make(map[string]json.RawMessage, len(tables))
	for table, rawRows := range tables {
		if table == "tenant" {
			result[table] = rawRows
		}
	}
	for _, table := range order {
		rows, ok := rowsByTable[table]
		if !ok {
			continue
		}
		if err := r.rewriteReferences(table, rows); err != nil {
			return nil, err
		}
		if err := r.encryptTargetSensitivePayloads(table, rows); err != nil {
			return nil, err
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		result[table] = raw
	}
	return result, nil
}

func (r *tenantRestoreRewriter) rewriteRows(table string, rawRows json.RawMessage) (json.RawMessage, error) {
	rows, err := decodeRestoreRows(rawRows)
	if err != nil {
		return nil, err
	}
	if err = r.decryptSourceSensitivePayloads(table, rows); err != nil {
		return nil, err
	}
	r.registerRows(table, rows)
	if err = r.rewriteReferences(table, rows); err != nil {
		return nil, err
	}
	if err = r.encryptTargetSensitivePayloads(table, rows); err != nil {
		return nil, err
	}
	return json.Marshal(rows)
}

func (r *tenantRestoreRewriter) registerRows(table string, rows []map[string]interface{}) {
	for _, row := range rows {
		row["tenant_id"] = r.newTenantId
		oldId, ok := row["id"]
		if !ok || isZeroRestoreRef(oldId) {
			continue
		}
		key, ok := restoreRefKey(oldId)
		if !ok {
			continue
		}
		newId := restoreIdValue(oldId, r.nextId())
		row["id"] = newId
		if r.idMaps[table] == nil {
			r.idMaps[table] = map[string]interface{}{}
		}
		r.idMaps[table][key] = newId
	}
}

func (r *tenantRestoreRewriter) rewriteReferences(table string, rows []map[string]interface{}) error {
	refs := tenantRestoreReferenceColumns[table]
	for _, row := range rows {
		// A backup is not proof of current directory membership or a reusable login challenge.
		if table == "admin_identity_source" {
			row["status"] = 2
			row["version"] = restoreInt64(row["version"]) + 1
		}
		if table == "admin_external_identity" {
			row["valid_until"] = "1970-01-01T00:00:00Z"
			row["source_version"] = 0
		}
		if table == "admin_identity_ticket" {
			row["expires_at"] = "1970-01-01T00:00:00Z"
		}
		if table == "admin_identity_sync_run" {
			row["status"] = "failed"
			row["snapshot"] = map[string]any{}
			row["error_message"] = "备份恢复后请重新预览"
		}

		for column, refTable := range refs {
			value, exists := row[column]
			if !exists || isZeroRestoreRef(value) {
				continue
			}
			if restoreReferenceWillBeCleared(table, column, row) {
				continue
			}
			newValue, ok := r.lookupReference(refTable, value)
			if !ok {
				// Delivery snapshots outlive deleted notices and accounts. Drop
				// missing references when cloning instead of retaining old tenant IDs.
				if table == "notification_delivery" || flowSnapshotReferences[table+"."+column] {
					row[column] = int64(0)
					continue
				}
				return fmt.Errorf("restore %s.%s references missing %s row %v", table, column, refTable, value)
			}
			row[column] = newValue
		}
		if err := r.rewriteIdentityOrganization(table, row); err != nil {
			return err
		}
		if err := r.rewriteFlowConfig(table, row); err != nil {
			return err
		}

		if table == "admin_notice" || table == "notification_delivery" {
			column := "delivery_settings"
			if table == "notification_delivery" {
				column = "payload"
			}
			if value, exists := row[column]; exists {
				settings := restoreJSONObject(value)
				if value := settings["smsTemplateId"]; !isZeroRestoreRef(value) {
					if mapped, ok := r.lookupReference("sms_template", value); ok {
						settings["smsTemplateId"] = mapped
					} else {
						settings["smsTemplateId"] = int64(0)
					}
				}
				row[column] = settings
			}
		}
		if stringFromJSON(row["channel"]) == "inbox" {
			if table == "job_alert_rule" {
				receivers := restoreStringSlice(row["receivers"])
				for i, receiver := range receivers {
					value, ok := r.lookupReference("admin_user", receiver)
					if !ok {
						return fmt.Errorf("restore inbox rule receiver is missing")
					}
					receivers[i] = stringFromJSON(value)
				}
				row["receivers"] = receivers
			} else if table == "job_alert_event" {
				value, ok := r.lookupReference("admin_user", row["receiver"])
				if !ok {
					value = int64(0)
				}
				row["receiver"] = stringFromJSON(value)
			}
		}
		if table == "auth_session_version" {
			var refTable string
			switch stringFromJSON(row["principal_type"]) {
			case "admin":
				refTable = "admin_user"
			case "member":
				refTable = "tenant_member"
			default:
				return fmt.Errorf("restore auth_session_version has invalid principal_type %q", stringFromJSON(row["principal_type"]))
			}
			newValue, ok := r.lookupReference(refTable, row["principal_id"])
			if !ok {
				return fmt.Errorf("restore auth_session_version.principal_id references missing %s row %v", refTable, row["principal_id"])
			}
			row["principal_id"] = newValue
		}
		if table == "admin_user" {
			if postIds, ok := row["post_ids"].(string); ok {
				rewritten, err := r.rewriteCSVReferences("admin_post", postIds)
				if err != nil {
					return fmt.Errorf("restore admin_user.post_ids: %w", err)
				}
				row["post_ids"] = rewritten
			}
		}
		if table == "admin_notice" && stringFromJSON(row["target_type"]) == "users" {
			rewritten, err := r.rewriteJSONReferences("admin_user", row["target_ids"])
			if err != nil {
				return fmt.Errorf("restore admin_notice.target_ids: %w", err)
			}
			row["target_ids"] = rewritten
		}
		if table == "tenant_member_notice" {
			var refTable string
			switch stringFromJSON(row["target_type"]) {
			case "groups":
				refTable = "tenant_member_group"
			case "members":
				refTable = "tenant_member"
			}
			if refTable != "" {
				rewritten, err := r.rewriteJSONReferences(refTable, row["target_ids"])
				if err != nil {
					return fmt.Errorf("restore tenant_member_notice.target_ids: %w", err)
				}
				row["target_ids"] = rewritten
			}
		}
		if table == "admin_menu" || table == "admin_dept" {
			if treePath, ok := row["tree_path"].(string); ok {
				rewritten, err := r.rewriteTreePath(table, treePath)
				if err != nil {
					return fmt.Errorf("restore %s.tree_path: %w", table, err)
				}
				row["tree_path"] = rewritten
			}
		}
		if table == "tenant_order" {
			if orderNo := strings.TrimSpace(stringFromJSON(row["order_no"])); orderNo != "" {
				row["order_no"] = restoreUniqueText(orderNo, r.newTenantId, 64)
			}
		}
		if table == "tenant_payment" {
			if tradeNo := strings.TrimSpace(stringFromJSON(row["provider_trade_no"])); tradeNo != "" {
				tradeNo = restoreUniqueText(tradeNo, r.newTenantId, 128)
				row["provider_trade_no"] = tradeNo
				if callbackId, err := normalizePaymentCallbackKey(stringFromJSON(row["provider"]), tradeNo); err == nil {
					row["callback_id"] = callbackId
				}
			} else if callbackId := strings.TrimSpace(stringFromJSON(row["callback_id"])); callbackId != "" {
				row["callback_id"] = restoreUniqueText(callbackId, r.newTenantId, 192)
			}
		}
		if table == "agent_node" {
			credentialID := fmt.Sprintf("%s:%v", r.newTenantId, row["id"])
			tokenDigest := sha256.Sum256([]byte("vogo:restored-agent-token:" + credentialID))
			secretDigest := sha256.Sum256([]byte("vogo:invalid-restored-agent-secret:" + credentialID))
			row["token_id"] = fmt.Sprintf("%x", tokenDigest[:12])
			row["secret_hash"] = fmt.Sprintf("%x", secretDigest[:])
			row["status"] = "pending"
			row["available_slots"] = 0
			row["credential_expires_at"] = nil
			row["certificate_fingerprint"] = ""
		}
		if table == "agent_enrollment_ticket" {
			row["status"] = "revoked"
			row["used_at"] = nil
			row["used_machine_id"] = ""
			row["used_agent_id"] = ""
		}
		if table == "agent_node_certificate" {
			row["status"] = "revoked"
			row["revoked_at"] = time.Now().UTC().Format(time.RFC3339)
		}
		if table == "agent_configuration" {
			settings := restoreJSONObject(row["settings"])
			delete(settings, agentsecret.ConfigurationSecretSettingsKey)
			row["settings"] = settings
			row["status"] = "disabled"
		}
		if table == "job_definition" {
			row["api_trigger_enabled"] = false
			row["status"] = "disabled"
			row["next_trigger_at"] = nil
		}
		if table == "job_alert_rule" {
			row["status"] = "disabled"
		}
		if table == "job_alert_event" {
			row["status"] = "cancelled"
			row["sent_at"] = nil
		}
		if table == "job_execution" && restoreJobExecutionActive(stringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["timeout_at"] = nil
			row["progress"] = 100
		}
		if table == "job_execution_shard" && restoreJobExecutionActive(stringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["preferred_agent_id"] = 0
			row["assigned_agent_id"] = 0
		}
		if table == "job_execution_attempt" && restoreJobExecutionActive(stringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["agent_id"] = 0
			row["lease_expires_at"] = nil
		}
	}
	return nil
}

func restoreReferenceWillBeCleared(table, column string, row map[string]interface{}) bool {
	if !restoreJobExecutionActive(stringFromJSON(row["status"])) {
		return false
	}
	return (table == "job_execution_shard" && (column == "preferred_agent_id" || column == "assigned_agent_id")) ||
		(table == "job_execution_attempt" && column == "agent_id")
}

func restoreJobExecutionActive(status string) bool {
	switch status {
	case "queued", "dispatching", "running", "cancelling":
		return true
	default:
		return false
	}
}

func (r *tenantRestoreRewriter) decryptSourceSensitivePayloads(table string, rows []map[string]interface{}) error {
	if table == "agent_certificate_authority" && len(r.agentSecretKeyring.Primary) > 0 {
		for _, row := range rows {
			entityID := restoreInt64(row["id"])
			envelope, err := restoreAgentSecretEnvelope(row["private_key_ciphertext"])
			if err != nil {
				return fmt.Errorf("decrypt source Agent CA %d: %w", entityID, err)
			}
			plain, _, err := agentsecret.DecryptWithKeyring(r.agentSecretKeyring, r.oldTenantId, entityID, agentsecret.PurposeCAPrivateKey, envelope)
			if err != nil {
				return fmt.Errorf("decrypt source Agent CA %d: %w", entityID, err)
			}
			row["private_key_ciphertext"] = string(plain)
		}
	}
	if len(r.jobPayloadKey) == 0 {
		return nil
	}
	for _, row := range rows {
		entityID := restoreInt64(row["id"])
		switch table {
		case "admin_external_identity":
			payload := restoreJSONObject(row["snapshot"])
			if len(payload) == 0 {
				continue
			}
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, identityEmployeePurpose, payload)
			if err != nil {
				return err
			}
			row["snapshot"] = plain
		case "admin_identity_source", "admin_identity_sync_run", "notification_channel", "notification_delivery":
			column, purpose := "settings", notificationChannelPurpose
			if table == "admin_identity_source" {
				purpose = identityConfigPurpose
			}
			if table == "admin_identity_sync_run" {
				column, purpose = "snapshot", identitySnapshotPurpose
			}
			if table == "notification_delivery" {
				column, purpose = "payload", notificationPayloadPurpose
			}
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, purpose, restoreJSONObject(row[column]))
			if err != nil {
				return err
			}
			row[column] = plain
		case "job_definition":
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeJobHandlerParams, restoreJSONObject(row["handler_params"]))
			if err != nil {
				return fmt.Errorf("decrypt source job definition %d: %w", entityID, err)
			}
			row["handler_params"] = plain
		case "job_execution":
			jobID := restoreInt64(row["job_id"])
			snapshot := restoreJSONObject(row["definition_snapshot"])
			plainHandler, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, jobID, jobpayload.PurposeExecutionHandlerParams, restoreJSONObject(snapshot["handlerParams"]))
			if err != nil {
				return fmt.Errorf("decrypt source execution %d definition: %w", entityID, err)
			}
			snapshot["handlerParams"] = plainHandler
			plainTrigger, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, jobID, jobpayload.PurposeTriggerParams, restoreJSONObject(row["trigger_params"]))
			if err != nil {
				return fmt.Errorf("decrypt source execution %d trigger: %w", entityID, err)
			}
			row["definition_snapshot"], row["trigger_params"] = snapshot, plainTrigger
		case "job_alert_rule":
			receivers := restoreStringSlice(row["receivers"])
			for index, stored := range receivers {
				plain, _, err := jobpayload.DecryptText(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeAlertRuleReceiver, stored)
				if err != nil {
					return fmt.Errorf("decrypt source alert rule %d: %w", entityID, err)
				}
				receivers[index] = plain
			}
			row["receivers"] = receivers
		case "job_alert_event":
			plain, _, err := jobpayload.DecryptText(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeAlertEventReceiver, stringFromJSON(row["receiver"]))
			if err != nil {
				return fmt.Errorf("decrypt source alert event %d: %w", entityID, err)
			}
			row["receiver"] = plain
		}
	}
	return nil
}

func (r *tenantRestoreRewriter) encryptTargetSensitivePayloads(table string, rows []map[string]interface{}) error {
	if table == "agent_certificate_authority" && len(r.agentSecretKeyring.Primary) > 0 {
		for _, row := range rows {
			entityID := restoreInt64(row["id"])
			envelope, err := agentsecret.EncryptWithKeyring(r.agentSecretKeyring, r.newTenantId, entityID, agentsecret.PurposeCAPrivateKey, []byte(stringFromJSON(row["private_key_ciphertext"])))
			if err != nil {
				return err
			}
			row["private_key_ciphertext"] = envelope
		}
	}
	if len(r.jobPayloadKey) == 0 {
		return nil
	}
	for _, row := range rows {
		entityID := restoreInt64(row["id"])
		switch table {
		case "admin_external_identity":
			payload := restoreJSONObject(row["snapshot"])
			if len(payload) == 0 {
				continue
			}
			sealed, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, identityEmployeePurpose, payload)
			if err != nil {
				return err
			}
			row["snapshot"] = sealed
		case "admin_identity_source", "admin_identity_sync_run", "notification_channel", "notification_delivery":
			column, purpose := "settings", notificationChannelPurpose
			if table == "admin_identity_source" {
				purpose = identityConfigPurpose
			}
			if table == "admin_identity_sync_run" {
				column, purpose = "snapshot", identitySnapshotPurpose
			}
			if table == "notification_delivery" {
				column, purpose = "payload", notificationPayloadPurpose
			}
			encrypted, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, purpose, restoreJSONObject(row[column]))
			if err != nil {
				return err
			}
			row[column] = encrypted
		case "job_definition":
			encrypted, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeJobHandlerParams, restoreJSONObject(row["handler_params"]))
			if err != nil {
				return err
			}
			row["handler_params"] = encrypted
		case "job_execution":
			jobID := restoreInt64(row["job_id"])
			snapshot := restoreJSONObject(row["definition_snapshot"])
			encryptedHandler, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, jobID, jobpayload.PurposeExecutionHandlerParams, restoreJSONObject(snapshot["handlerParams"]))
			if err != nil {
				return err
			}
			snapshot["handlerParams"] = encryptedHandler
			encryptedTrigger, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, jobID, jobpayload.PurposeTriggerParams, restoreJSONObject(row["trigger_params"]))
			if err != nil {
				return err
			}
			row["definition_snapshot"], row["trigger_params"] = snapshot, encryptedTrigger
		case "job_alert_rule":
			receivers := restoreStringSlice(row["receivers"])
			for index, receiver := range receivers {
				encrypted, err := jobpayload.EncryptText(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeAlertRuleReceiver, receiver)
				if err != nil {
					return err
				}
				receivers[index] = encrypted
			}
			row["receivers"] = receivers
		case "job_alert_event":
			plainReceiver := stringFromJSON(row["receiver"])
			encrypted, err := jobpayload.EncryptText(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeAlertEventReceiver, plainReceiver)
			if err != nil {
				return err
			}
			row["receiver"] = encrypted
			ruleID := restoreInt64(row["rule_id"])
			channel := stringFromJSON(row["channel"])
			fingerprint, err := jobpayload.AlertReceiverFingerprint(r.jobPayloadKey, r.newTenantId, ruleID, channel, plainReceiver)
			if err != nil {
				return err
			}
			payload := restoreJSONObject(row["payload"])
			payload["receiverFingerprint"] = fingerprint
			row["payload"] = payload
			row["dedupe_key"] = fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s",
				restoreInt64(row["execution_id"]), stringFromJSON(row["event_type"]), ruleID, fingerprint)
		}
	}
	return nil
}

func restoreAgentSecretEnvelope(value interface{}) (agentsecret.Envelope, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return agentsecret.Envelope{}, err
	}
	var envelope agentsecret.Envelope
	if err = json.Unmarshal(raw, &envelope); err != nil {
		return envelope, err
	}
	return envelope, nil
}

func restoreJSONObject(value interface{}) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{}
	}
	if object, ok := value.(map[string]interface{}); ok && object != nil {
		return object
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return map[string]interface{}{}
	}
	var object map[string]interface{}
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return map[string]interface{}{}
	}
	return object
}

func restoreStringSlice(value interface{}) []string {
	raw, _ := json.Marshal(value)
	var values []string
	_ = json.Unmarshal(raw, &values)
	return values
}

func restoreInt64(value interface{}) int64 {
	key, ok := restoreRefKey(value)
	if !ok {
		return 0
	}
	parsed, _ := strconv.ParseInt(key, 10, 64)
	return parsed
}

func (r *tenantRestoreRewriter) lookupReference(table string, value interface{}) (interface{}, bool) {
	if isZeroRestoreRef(value) {
		return nil, false
	}
	key, ok := restoreRefKey(value)
	if !ok {
		return nil, false
	}
	if tableMap := r.idMaps[table]; tableMap != nil {
		newValue, ok := tableMap[key]
		return newValue, ok
	}
	return nil, false
}

func (r *tenantRestoreRewriter) rewriteCSVReferences(table, value string) (string, error) {
	parts := strings.Split(value, ",")
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if newValue, ok := r.lookupReference(table, part); ok {
			parts[i] = fmt.Sprint(newValue)
		} else {
			return "", fmt.Errorf("references missing %s row %s", table, part)
		}
	}
	return strings.Join(parts, ","), nil
}

func (r *tenantRestoreRewriter) rewriteJSONReferences(table string, value interface{}) ([]interface{}, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var values []interface{}
	if err = json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	for i, value := range values {
		newValue, ok := r.lookupReference(table, value)
		if !ok {
			return nil, fmt.Errorf("references missing %s row %v", table, value)
		}
		values[i] = newValue
	}
	return values, nil
}

func (r *tenantRestoreRewriter) rewriteTreePath(table, value string) (string, error) {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		if part == "" || part == "0" {
			continue
		}
		if newValue, ok := r.lookupReference(table, part); ok {
			parts[i] = fmt.Sprint(newValue)
		} else {
			return "", fmt.Errorf("references missing %s row %s", table, part)
		}
	}
	return strings.Join(parts, "/"), nil
}

func decodeRestoreRows(rawRows json.RawMessage) ([]map[string]interface{}, error) {
	if len(rawRows) == 0 || string(rawRows) == "[]" {
		return []map[string]interface{}{}, nil
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(rawRows, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []map[string]interface{}{}
	}
	return rows, nil
}

func restoreIdValue(oldValue interface{}, newId int64) interface{} {
	switch oldValue.(type) {
	case string:
		return strconv.FormatInt(newId, 10)
	default:
		return newId
	}
}

func restoreRefKey(value interface{}) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return "", false
		}
		return v, true
	case float64:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int:
		return strconv.Itoa(v), true
	case json.Number:
		return v.String(), true
	default:
		text := strings.TrimSpace(fmt.Sprint(v))
		return text, text != ""
	}
}

func isZeroRestoreRef(value interface{}) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		v = strings.TrimSpace(v)
		return v == "" || v == "0"
	case float64:
		return v == 0
	case int64:
		return v == 0
	case int:
		return v == 0
	case json.Number:
		return v.String() == "0"
	default:
		return false
	}
}

func stringFromJSON(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func restoreUniqueText(value, suffix string, maxLen int) string {
	value = strings.TrimSpace(value)
	suffix = "-" + strings.TrimSpace(suffix)
	if value == "" {
		return strings.TrimPrefix(suffix, "-")
	}
	valueRunes := []rune(value)
	suffixRunes := []rune(suffix)
	if maxLen <= 0 || len(valueRunes)+len(suffixRunes) <= maxLen {
		return value + suffix
	}
	keep := maxLen - len(suffixRunes)
	if keep <= 0 {
		suffix = strings.TrimPrefix(suffix, "-")
		suffixRunes = []rune(suffix)
		if len(suffixRunes) <= maxLen {
			return suffix
		}
		return string(suffixRunes[:maxLen])
	}
	return string(valueRunes[:keep]) + suffix
}

func queryJSON(tx gdb.TX, sql string, args ...interface{}) (string, error) {
	val, err := tx.GetValue(sql, args...)
	if err != nil {
		return "", err
	}
	if val.IsNil() {
		return "[]", nil
	}
	return val.String(), nil
}
