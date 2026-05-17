package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	"tenant_invoice",
	"tenant_contract",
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
		SELECT id, tenant_id, type, status, path, size, error, remark, created_by,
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
	if _, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO public.tenant_backup_record
			(id, tenant_id, type, status, path, remark, created_by, created_at, updated_at)
		VALUES ($1, $2, 'manual', 'running', $3, $4, $5, $6, $6)
	`, id, req.TenantId, path, req.Remark, ctxUserId(ctx), now); err != nil {
		return nil, err
	}

	size, exportErr := s.exportToPath(ctx, req.TenantId, path, now)
	status := "success"
	errText := ""
	if exportErr != nil {
		status = "failed"
		errText = exportErr.Error()
	}
	_, updateErr := g.DB().Ctx(ctx).Exec(ctx, `
		UPDATE public.tenant_backup_record
		   SET status = $1, size = $2, error = $3, updated_at = NOW()
		 WHERE id = $4
	`, status, size, errText, id)
	if exportErr != nil {
		return nil, exportErr
	}
	if updateErr != nil {
		return nil, updateErr
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "export", req.TenantId, nil, map[string]interface{}{"backupId": id, "path": path})
	return &v1.TenantBackupExportRes{Id: id, Path: path, Size: size}, nil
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
	if targetTenantId != record.TenantId {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "当前仅支持恢复到原租户ID")
	}
	if err := validateTenantId(targetTenantId); err != nil {
		return nil, err
	}
	if err := s.restoreFromPath(ctx, record.Path, targetTenantId); err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant_backup", "restore", targetTenantId, nil, map[string]interface{}{"backupId": req.Id})
	return &v1.TenantBackupRestoreRes{TenantId: targetTenantId}, nil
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

func (s *sTenantBackup) restoreFromPath(ctx context.Context, path, tenantId string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var snapshot tenantBackupSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	if snapshot.TenantId != tenantId {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份租户与恢复目标不一致")
	}

	if err = restoreTenantMetadata(ctx, tenantId, snapshot.PublicTables["tenant"]); err != nil {
		return err
	}
	scope, err := Tenant().getTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, table := range tenantBackupPublicArrayTables {
			rawRows, ok := snapshot.PublicTables[table]
			if !ok {
				continue
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM public.%s WHERE tenant_id = $1", table), tenantId); err != nil {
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

		if err := setTenantScopeTx(ctx, tx, tenantId, schemaName); err != nil {
			return err
		}
		for _, table := range tenantScopedTableNames() {
			rawRows, ok := snapshot.TenantTables[table]
			if !ok {
				continue
			}
			qualified, err := tenantQualifiedTable(schemaName, table)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1", qualified), tenantId); err != nil {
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

func restoreTenantMetadata(ctx context.Context, tenantId string, rawTenant json.RawMessage) error {
	if len(rawTenant) == 0 || string(rawTenant) == "{}" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "备份缺少租户元数据")
	}
	count, err := g.DB().Ctx(ctx).Raw(`SELECT COUNT(*) FROM public.tenant WHERE id = $1`, tenantId).Value()
	if err != nil {
		return err
	}
	if count.Int() == 0 {
		_, err = g.DB().Ctx(ctx).Exec(ctx, `
			INSERT INTO public.tenant
			SELECT * FROM jsonb_populate_record(NULL::public.tenant, $1::jsonb)
		`, string(rawTenant))
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		UPDATE public.tenant
		   SET deleted_by = NULL,
		       deleted_at = NULL,
		       archive_status = 'active',
		       archived_at = NULL,
		       purge_after = NULL,
		       updated_at = NOW()
		 WHERE id = $1
	`, tenantId)
	return err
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
