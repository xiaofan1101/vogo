package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
)

const (
	tenantDataExportCleanupBatch      = 100
	tenantDataExportCleanupMaxBatches = 20
)

// CleanupExpired 删除过了保留期的数据导出文件（本地文件、各次尝试留下的文件、对象存储里的对象），再把记录标记为
// expired。随每小时的运维历史数据清理执行；某条记录的文件删除失败时跳过它，下次再试，最后汇总报错
// （报错按编码创建，写进定时任务日志后按查看人的语言渲染）。
func (s *sTenantDataExport) CleanupExpired(ctx context.Context) error {
	var (
		errs   []error
		failed []string
	)
	for range tenantDataExportCleanupMaxBatches {
		query := dbmodel.Public(ctx, dao.TenantBackupRecord).Fields("id, tenant_id, status, driver, path, object_key, COALESCE(storage_config_id, 0) AS storage_config_id").
			Where(do.TenantBackupRecord{Type: tenantDataExportType}).WhereIn("status", []string{"success", "failed"}).
			Where("expires_at <= NOW()")
		if len(failed) > 0 {
			query = query.WhereNotIn("id", failed)
		}
		var rows []tenantDataExportRecord
		if err := query.Order("expires_at, id").Limit(tenantDataExportCleanupBatch).Scan(&rows); err != nil && !dbmodel.IsNoRows(err) {
			return errors.Join(append(errs, err)...)
		}
		for _, row := range rows {
			if err := expireTenantDataExport(ctx, row); err != nil {
				failed = append(failed, row.Id)
				errs = append(errs, inputerror.Wrap(err, "backup.data_export_cleanup_failed", i18n.Params{"tenant": row.TenantId, "id": row.Id}))
			}
		}
		if len(rows) < tenantDataExportCleanupBatch {
			break
		}
	}
	return errors.Join(errs...)
}

func expireTenantDataExport(ctx context.Context, row tenantDataExportRecord) error {
	if err := removeTenantDataExportFiles(ctx, row); err != nil {
		return err
	}
	_, err := dbmodel.Public(ctx, dao.TenantBackupRecord).
		Where(do.TenantBackupRecord{Id: row.Id, TenantId: row.TenantId, Type: tenantDataExportType, Status: row.Status}).
		Where("expires_at <= NOW()").
		Data(do.TenantBackupRecord{Status: "expired"}).Update()
	return err
}

// removeTenantDataExportFiles 删除记录指向的文件和同一导出各次尝试留下的文件；路径不在备份目录内时拒绝删除。
// 对象存储只删除记录指向的对象，用记录创建时选中的存储配置。
func removeTenantDataExportFiles(ctx context.Context, row tenantDataExportRecord) error {
	if _, err := strconv.ParseInt(row.Id, 10, 64); err != nil {
		return inputerror.Internal("backup.export_id_invalid")
	}
	root := g.Cfg().MustGet(ctx, "tenant.backup.path", "./storage/backups").String()
	path, err := validateTenantBackupDownloadPath(root, row.Path)
	if err != nil {
		return err
	}
	attempts, err := filepath.Glob(filepath.Join(filepath.Dir(path), row.Id+"-attempt-*.zip"))
	if err != nil {
		return err
	}
	for _, file := range append([]string{path}, attempts...) {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if row.StorageConfigId == 0 || strings.TrimSpace(row.ObjectKey) == "" {
		return nil
	}
	target, err := systemservice.LoadBackupStorageTarget(ctx, row.StorageConfigId)
	if err != nil {
		return err
	}
	return systemservice.DeletePrivateObject(ctx, target.Driver, strings.TrimRight(target.Endpoint, "/"), target.Bucket, row.ObjectKey,
		target.Region, target.AccessKey, target.SecretKey)
}
