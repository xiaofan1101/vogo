package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sTenantBackup struct{}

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
	newTenantId string
	nextId      func() int64
	idMaps      map[string]map[string]interface{}
}

type tenantBackupStorageResult struct {
	Driver    string
	ObjectKey string
	Url       string
}

type tenantBackupDownloadFile struct {
	Path     string
	Url      string
	FileName string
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
	"admin_user": {
		"dept_id": "admin_dept",
	},
	"admin_user_role": {
		"role_id": "admin_role",
		"user_id": "admin_user",
	},
	"admin_menu": {
		"pid": "admin_menu",
	},
	"admin_role_menu": {
		"menu_id": "admin_menu",
		"role_id": "admin_role",
	},
	"admin_dept": {
		"pid": "admin_dept",
	},
	"sys_attachment_delete_queue": {
		"attachment_id": "sys_attachment",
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
}

func tenantBackupFileName(tenantId string, now time.Time) (string, error) {
	if err := validateTenantId(tenantId); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s.json", tenantId, now.UTC().Format("20060102150405")), nil
}

func tenantBackupPath(root, tenantId string, now time.Time) (string, error) {
	name, err := tenantBackupFileName(tenantId, now)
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
	driver := strings.ToLower(strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.backupDriver", "").String()))
	if driver == "" {
		driver = strings.ToLower(strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.backup.driver", "local").String()))
	}
	if driver == "" {
		return "local"
	}
	return driver
}

func tenantBackupStorageConfig(ctx context.Context, driver, key, fallback string) string {
	value := strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.backup."+driver+"."+key, "").String())
	if value != "" {
		return value
	}
	return strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+driver+"."+key, fallback).String())
}

func (s *sTenantBackup) List(ctx context.Context, req *v1.TenantBackupListReq) (*v1.TenantBackupListRes, error) {
	where := "1=1"
	args := []interface{}{}
	argIdx := 1
	if req.TenantId != "" {
		where += fmt.Sprintf(" AND tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.Type != "" {
		where += fmt.Sprintf(" AND type = $%d", argIdx)
		args = append(args, req.Type)
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_backup_record WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, tenant_id, type, status, driver, path, url, size, error, remark, created_by,
		       COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_backup_record
		 WHERE %s
		 ORDER BY created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.TenantBackupItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantBackupItem{}
	}
	return &v1.TenantBackupListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sTenantBackup) Export(ctx context.Context, req *v1.TenantBackupExportReq) (*v1.TenantBackupExportRes, error) {
	if err := validateTenantId(req.TenantId); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	root := g.Cfg().MustGet(ctx, "tenant.backupPath", "./storage/backups").String()
	path, err := tenantBackupPath(root, req.TenantId, now)
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%d", utility.GenID())
	driver := tenantBackupStorageDriver(ctx)
	if _, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO public.tenant_backup_record
			(id, tenant_id, type, status, driver, path, remark, created_by, created_at, updated_at)
		VALUES ($1, $2, 'manual', 'queued', $3, $4, $5, $6, $7, $7)
	`, id, req.TenantId, driver, path, req.Remark, ctxUserId(ctx), now); err != nil {
		return nil, err
	}

	go s.runExportJob(context.Background(), id, req.TenantId, path)
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "export", req.TenantId, nil, map[string]interface{}{"backupId": id, "path": path})
	return &v1.TenantBackupExportRes{Id: id, Path: path, Size: 0, Status: "queued"}, nil
}

func (s *sTenantBackup) runExportJob(ctx context.Context, id, tenantId, path string) {
	_, _ = g.DB().Ctx(ctx).Exec(ctx, `
		UPDATE public.tenant_backup_record
		   SET status = 'running', updated_at = NOW()
		 WHERE id = $1
	`, id)

	size, exportErr := s.exportToPath(ctx, tenantId, path, time.Now().UTC())
	storage := tenantBackupStorageResult{Driver: tenantBackupStorageDriver(ctx), ObjectKey: path}
	if exportErr == nil {
		storage, exportErr = syncTenantBackupObject(ctx, tenantId, path)
	}

	status := "success"
	errText := ""
	if exportErr != nil {
		status = "failed"
		errText = exportErr.Error()
	}
	_, _ = g.DB().Ctx(ctx).Exec(ctx, `
		UPDATE public.tenant_backup_record
		   SET status = $1,
		       driver = $2,
		       object_key = $3,
		       url = $4,
		       size = $5,
		       error = $6,
		       updated_at = NOW()
		 WHERE id = $7
	`, status, storage.Driver, storage.ObjectKey, storage.Url, size, errText, id)
}

func (s *sTenantBackup) Restore(ctx context.Context, req *v1.TenantBackupRestoreReq) (*v1.TenantBackupRestoreRes, error) {
	var record struct {
		TenantId string `json:"tenant_id"`
		Path     string `json:"path"`
		Status   string `json:"status"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		`SELECT tenant_id, path, status FROM public.tenant_backup_record WHERE id = $1`,
		req.Id,
	).Scan(&record); err != nil {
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
	return &v1.TenantBackupRestoreRes{TenantId: targetTenantId}, nil
}

func (s *sTenantBackup) Download(ctx context.Context, id string) (tenantBackupDownloadFile, error) {
	var record struct {
		TenantId string `json:"tenant_id"`
		Status   string `json:"status"`
		Driver   string `json:"driver"`
		Path     string `json:"path"`
		Url      string `json:"url"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT tenant_id, status, driver, path, url
		  FROM public.tenant_backup_record
		 WHERE id = $1
	`, id).Scan(&record); err != nil {
		return tenantBackupDownloadFile{}, err
	}
	if record.Path == "" {
		return tenantBackupDownloadFile{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份不存在")
	}
	if record.Status != "success" {
		return tenantBackupDownloadFile{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份未成功完成，不能下载")
	}
	fileName := filepath.Base(record.Path)
	if strings.TrimSpace(record.Url) != "" && strings.ToLower(strings.TrimSpace(record.Driver)) != "local" {
		_ = Audit().RecordPlatform(ctx, "tenant_backup", "download", record.TenantId, nil, map[string]interface{}{"backupId": id})
		return tenantBackupDownloadFile{Url: record.Url, FileName: fileName}, nil
	}
	root := g.Cfg().MustGet(ctx, "tenant.backupPath", "./storage/backups").String()
	path, err := validateTenantBackupDownloadPath(root, record.Path)
	if err != nil {
		return tenantBackupDownloadFile{}, err
	}
	if !gfile.Exists(path) {
		return tenantBackupDownloadFile{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份文件不存在")
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "download", record.TenantId, nil, map[string]interface{}{"backupId": id})
	return tenantBackupDownloadFile{Path: path, FileName: fileName}, nil
}

func (s *sTenantBackup) exportToPath(ctx context.Context, tenantId, path string, now time.Time) (int64, error) {
	if err := gfile.Mkdir(filepath.Dir(path)); err != nil {
		return 0, err
	}
	snapshot := tenantBackupSnapshot{
		TenantId:     tenantId,
		CreatedAt:    now.Format(time.RFC3339),
		PublicTables: map[string]json.RawMessage{},
		TenantTables: map[string]json.RawMessage{},
	}

	tenantJSON, err := queryJSON(ctx, `
		SELECT COALESCE(row_to_json(t), '{}'::json)::text
		  FROM (SELECT * FROM public.tenant WHERE id = $1) t
	`, tenantId)
	if err != nil {
		return 0, err
	}
	if tenantJSON == "{}" {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户不存在")
	}
	snapshot.PublicTables["tenant"] = json.RawMessage(tenantJSON)

	for _, table := range tenantBackupPublicArrayTables {
		data, err := queryJSON(ctx, fmt.Sprintf(`
			SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json)::text
			  FROM (SELECT * FROM public.%s WHERE tenant_id = $1) t
		`, table), tenantId)
		if err != nil {
			return 0, err
		}
		snapshot.PublicTables[table] = json.RawMessage(data)
	}

	for _, table := range tenantScopedTableNames() {
		qualified, err := Tenant().QualifiedTable(ctx, tenantId, table)
		if err != nil {
			return 0, err
		}
		data, err := queryJSON(ctx, fmt.Sprintf(`
			SELECT COALESCE(json_agg(row_to_json(t)), '[]'::json)::text
			  FROM (SELECT * FROM %s WHERE tenant_id = $1) t
		`, qualified), tenantId)
		if err != nil {
			return 0, err
		}
		snapshot.TenantTables[table] = json.RawMessage(data)
	}

	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return 0, err
	}
	if err = os.WriteFile(path, raw, 0o600); err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func syncTenantBackupObject(ctx context.Context, tenantId, localPath string) (tenantBackupStorageResult, error) {
	driver := tenantBackupStorageDriver(ctx)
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
	resp, err := http.DefaultClient.Do(httpReq)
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
	resp, err := http.DefaultClient.Do(httpReq)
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

	metadata, err := buildRestoredTenantMetadata(sourceTenantId, targetTenantId, targetName, snapshot.PublicTables["tenant"])
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(metadata.SchemaMode, metadata.SchemaName)
	if err != nil {
		return err
	}

	publicTables := snapshot.PublicTables
	tenantTables := snapshot.TenantTables
	if sourceTenantId != targetTenantId {
		rewriter := newTenantRestoreRewriter(sourceTenantId, targetTenantId, utility.GenID)
		publicTables, err = rewriter.rewriteTableSet(snapshot.PublicTables, tenantBackupPublicArrayTables)
		if err != nil {
			return err
		}
		tenantTables, err = rewriter.rewriteTableSet(snapshot.TenantTables, tenantScopedTableNames())
		if err != nil {
			return err
		}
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
		return nil
	})
}

func restoreTenantMetadataTx(ctx context.Context, tx gdb.TX, sourceTenantId, targetTenantId string, rawTenant json.RawMessage) error {
	if len(rawTenant) == 0 || string(rawTenant) == "{}" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份缺少租户元数据")
	}
	count, err := tx.Model("public.tenant").Ctx(ctx).Where("id", targetTenantId).Count()
	if err != nil {
		return err
	}
	if sourceTenantId != targetTenantId && count > 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "目标租户已存在")
	}
	if count == 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO public.tenant
			SELECT * FROM jsonb_populate_record(NULL::public.tenant, $1::jsonb)
		`, string(rawTenant))
		return err
	}
	_, err = tx.ExecContext(ctx, `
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
		r.rewriteReferences(table, rows)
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
	r.registerRows(table, rows)
	r.rewriteReferences(table, rows)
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

func (r *tenantRestoreRewriter) rewriteReferences(table string, rows []map[string]interface{}) {
	refs := tenantRestoreReferenceColumns[table]
	for _, row := range rows {
		for column, refTable := range refs {
			if newValue, ok := r.lookupReference(refTable, row[column]); ok {
				row[column] = newValue
			}
		}
		if table == "admin_user" {
			if postIds, ok := row["post_ids"].(string); ok {
				row["post_ids"] = r.rewriteCSVReferences("admin_post", postIds)
			}
		}
		if table == "admin_menu" || table == "admin_dept" {
			if treePath, ok := row["tree_path"].(string); ok {
				row["tree_path"] = r.rewriteTreePath(table, treePath)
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
	}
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

func (r *tenantRestoreRewriter) rewriteCSVReferences(table, value string) string {
	parts := strings.Split(value, ",")
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if newValue, ok := r.lookupReference(table, part); ok {
			parts[i] = fmt.Sprint(newValue)
		} else {
			parts[i] = part
		}
	}
	return strings.Join(parts, ",")
}

func (r *tenantRestoreRewriter) rewriteTreePath(table, value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		if part == "" || part == "0" {
			continue
		}
		if newValue, ok := r.lookupReference(table, part); ok {
			parts[i] = fmt.Sprint(newValue)
		}
	}
	return strings.Join(parts, "/")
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

func queryJSON(ctx context.Context, sql string, args ...interface{}) (string, error) {
	val, err := g.DB().Ctx(ctx).Raw(sql, args...).Value()
	if err != nil {
		return "", err
	}
	if val.IsNil() {
		return "[]", nil
	}
	return val.String(), nil
}
