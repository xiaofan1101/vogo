package backup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// 租户自助数据导出复用备份任务表和 worker（类型 data_export）：同一套租约、重试、超时、快照和对象存储上传。
// 与备份的区别：租户自己发起，内容剔除凭据和密文、附带全部附件原文件，按保留期自动清理，不能用于恢复。
const (
	tenantDataExportType             = "data_export"
	tenantDataExportListCode         = "system:data-export:list"
	tenantDataExportCreateCode       = "system:data-export:create"
	tenantDataExportDownloadCode     = "system:data-export:download"
	tenantDataExportRetentionKey     = "export.retentionDays"
	tenantDataExportDefaultRetention = 7
	tenantDataExportMaxRetention     = 90
	tenantDataExportUnfinishedIndex  = "uk_tenant_data_export_unfinished"
	tenantDataExportUnfinishedKey    = "backup.data_export_in_progress"
	tenantDataExportHiddenFieldKey   = "backup.data_export_hidden_fields"
)

type TenantDataExportService struct{}

func NewTenantDataExportService() *TenantDataExportService { return &TenantDataExportService{} }

type tenantDataExportRecord struct {
	Id        string `json:"id"`
	TenantId  string `json:"tenant_id"`
	Status    string `json:"status"`
	Driver    string `json:"driver"`
	Path      string `json:"path"`
	ObjectKey string `json:"object_key"`
	// StorageConfigId 是文件同步到的存储配置，0 表示只存本地备份目录。
	StorageConfigId int64       `json:"storage_config_id"`
	ExpiresAt       *gtime.Time `json:"expires_at"`
	Downloadable    bool        `json:"downloadable"`
}

// dataExportRetentionDays 读取租户的导出文件保留天数，与异步导出任务共用 export.retentionDays，收敛到 1～90 天。
func dataExportRetentionDays(ctx context.Context, tenantId string) int {
	days := configSvc.RuntimeIntForTenant(ctx, tenantId, tenantDataExportRetentionKey, tenantDataExportDefaultRetention)
	return min(max(days, 1), tenantDataExportMaxRetention)
}

// tenantDataExportPath 是导出文件的初始路径，实际文件按尝试另起名字（见 tenantBackupAttemptPath）。
func tenantDataExportPath(root, tenantId, exportId string, now time.Time) (string, error) {
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return "", err
	}
	if parsed, err := strconv.ParseInt(exportId, 10, 64); err != nil || parsed <= 0 {
		return "", inputerror.New(consts.CodeParamInvalid, "backup.export_id_invalid")
	}
	return filepath.Join(root, tenantId, fmt.Sprintf("%s-data-export-%s-%s.zip", tenantId, now.UTC().Format("20060102150405"), exportId)), nil
}

// currentDataExportTenant 返回当前登录的租户；平台租户不能使用数据导出（平台数据用数据库级备份保护）。
func currentDataExportTenant(ctx context.Context) (string, error) {
	tenantId := bizctx.TenantID(ctx)
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return "", err
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_data_export"); err != nil {
		return "", err
	}
	return tenantId, nil
}

// authorizeDataExport 在服务里复核当前租户、按钮权限，以及创建、下载时的字段权限；不只依赖路由中间件。
func authorizeDataExport(ctx context.Context, code string, needAllFields bool) (string, error) {
	tenantId, err := currentDataExportTenant(ctx)
	if err != nil {
		return "", err
	}
	if err := systemaccess.RequireAccessCode(ctx, code, "backup.data_export_forbidden"); err != nil {
		return "", err
	}
	if !needAllFields {
		return tenantId, nil
	}
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return "", err
	}
	// 导出包含每张表的所有字段，角色有隐藏字段时导出会绕过字段权限：沿用备份的同一校验。
	if validateBackupFieldAccess(policy, false) != nil {
		return "", inputerror.New(consts.CodeNoPermission, tenantDataExportHiddenFieldKey)
	}
	return tenantId, nil
}

func (s *TenantDataExportService) List(ctx context.Context, in *model.TenantDataExportListInput) (*model.TenantDataExportListOutput, error) {
	tenantId, err := authorizeDataExport(ctx, tenantDataExportListCode, false)
	if err != nil {
		return nil, err
	}
	output := &model.TenantDataExportListOutput{Items: []model.TenantDataExportItem{}, RetentionDays: dataExportRetentionDays(ctx, tenantId)}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := func() *gdb.Model {
			return currentTenantDataExports(pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord), tenantId)
		}
		total, err := query().Count()
		if err != nil {
			return err
		}
		output.Total = total
		unfinished, err := query().WhereIn("status", []string{"queued", "running"}).Count()
		if err != nil {
			return err
		}
		output.HasUnfinished = unfinished > 0
		if err := query().Fields(`id, size, created_by,
			CASE WHEN status = 'success' AND expires_at <= NOW() THEN 'expired' ELSE status END AS status,
			status = 'success' AND expires_at > NOW() AS downloadable,
			CASE WHEN status = 'failed' THEN error ELSE '' END AS error,
			COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
			COALESCE(to_char(finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS finished_at,
			COALESCE(to_char(expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS expires_at`).
			Order(listfilter.Order(ctx, "dataExport", "tenant_backup_record.", "tenant_backup_record.created_at DESC, tenant_backup_record.id DESC")).Page(in.Page, in.PageSize).Scan(&output.Items); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return fillDataExportCreatorNames(ctx, tx, tenantId, output.Items)
	})
	if err != nil {
		return nil, err
	}
	// 失败原因存编码（见 exportJobOutcome），按查看人的语言渲染。
	for i := range output.Items {
		output.Items[i].Error = i18n.T(ctx, output.Items[i].Error, nil)
	}
	return output, nil
}

func fillDataExportCreatorNames(ctx context.Context, tx gdb.TX, tenantId string, items []model.TenantDataExportItem) error {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if item.CreatedBy > 0 {
			ids = append(ids, item.CreatedBy)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var users []struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		RealName string `json:"real_name"`
	}
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Fields("id, username, real_name").
		Where(do.AdminUser{TenantId: tenantId}).WhereIn("id", ids).Scan(&users); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	names := make(map[int64]string, len(users))
	for _, user := range users {
		names[user.Id] = user.RealName
		if strings.TrimSpace(user.RealName) == "" {
			names[user.Id] = user.Username
		}
	}
	for i := range items {
		items[i].CreatedByName = names[items[i].CreatedBy]
	}
	return nil
}

// Create 为当前租户排队一个全量数据导出；每个租户同时只能有一个排队或执行中的导出。
func (s *TenantDataExportService) Create(ctx context.Context) (*model.TenantDataExportCreateOutput, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return nil, err
	}
	tenantId, err := authorizeDataExport(ctx, tenantDataExportCreateCode, true)
	if err != nil {
		return nil, err
	}
	unfinished, err := currentTenantDataExports(pgmodel.Public(ctx, dao.TenantBackupRecord), tenantId).
		WhereIn("status", []string{"queued", "running"}).Count()
	if err != nil {
		return nil, err
	}
	if unfinished > 0 {
		return nil, inputerror.New(consts.CodeParamInvalid, tenantDataExportUnfinishedKey)
	}
	exportId := strconv.FormatInt(snowflake.GenID(), 10)
	root := datadir.Path(datadir.Backups)
	path, err := tenantDataExportPath(root, tenantId, exportId, time.Now())
	if err != nil {
		return nil, err
	}
	if _, err := tenantBackupService.insertDataExportRecord(ctx, tenantId, exportId, path, bizctx.UserID(ctx), dataExportRetentionDays(ctx, tenantId)); err != nil {
		if isDataExportUnfinishedConflict(err) {
			return nil, inputerror.New(consts.CodeParamInvalid, tenantDataExportUnfinishedKey)
		}
		return nil, err
	}
	return &model.TenantDataExportCreateOutput{Id: exportId, Status: "queued"}, nil
}

// insertDataExportRecord 在独立短事务里登记排队的导出。到期时间先按创建时间计算（导出失败时用它清理残留文件），
// 成功时再从完成时间起重新计算。记下发起人的界面语言，后台生成导出包时说明文件按这个语言写。
func (s *TenantBackupService) insertDataExportRecord(ctx context.Context, tenantId, exportId, path string, createdBy int64, retentionDays int) (tenantBackupExportJob, error) {
	language := string(i18n.FromContext(ctx))
	return newExportJob(ctx, exportId, tenantId, path, tenantDataExportType, func(ctx context.Context, tx gdb.TX, job tenantBackupExportJob) error {
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Data(do.TenantBackupRecord{
			Id: job.id, TenantId: tenantId, Type: tenantDataExportType, Status: "queued", Driver: job.driver,
			StorageConfigId: storageConfigIdValue(job.storageConfigId), Path: path, Language: language,
			CreatedBy: createdBy, ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Duration(retentionDays) * 24 * time.Hour)),
		}).Insert()
		return err
	})
}

func isDataExportUnfinishedConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == tenantDataExportUnfinishedIndex
}

// Download 只允许下载本租户已成功且未过保留期的导出；本地文件走受控的文件下载，对象存储签 300 秒的临时地址。
func (s *TenantDataExportService) Download(ctx context.Context, id string) (model.TenantBackupDownloadOutput, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	tenantId, err := authorizeDataExport(ctx, tenantDataExportDownloadCode, true)
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	record, err := loadTenantDataExportRecord(ctx, tenantId, strings.TrimSpace(id))
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	switch {
	case record.Id == "":
		// 别的租户的记录与不存在的记录返回同一提示，不暴露记录是否存在。
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.data_export_not_found")
	case record.Status == "success" && !record.Downloadable, record.Status == "expired":
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.data_export_expired")
	case record.Status != "success":
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.data_export_unfinished")
	}
	return resolveTenantBackupTransfer(ctx, tenantBackupTransferRecord{
		TenantId: record.TenantId, Status: record.Status, Driver: record.Driver, Path: record.Path, ObjectKey: record.ObjectKey,
		StorageConfigId: record.StorageConfigId,
	}, fmt.Sprintf("%s-data-export-%s.zip", tenantId, record.Id))
}

// currentTenantDataExports 只取这个租户号当前这一任租户的导出记录。删除、清除后用原租户号重新开通时，旧租户的数据都清掉了，
// 但导出记录在平台表里、按租户号查会查到，旧租户的全量导出包（含会员资料）就落到了新租户手里；只认租户行创建之后的记录。
func currentTenantDataExports(model *gdb.Model, tenantId string) *gdb.Model {
	return model.Where(do.TenantBackupRecord{TenantId: tenantId, Type: tenantDataExportType}).
		Where("tenant_backup_record.created_at >= (SELECT current_tenant.created_at FROM public.tenant current_tenant WHERE current_tenant.id = ?)", tenantId)
}

// loadTenantDataExportRecord 按 ID、当前租户和类型读取记录：服务层校验归属，不依赖调用方传入的租户。
func loadTenantDataExportRecord(ctx context.Context, tenantId, id string) (record tenantDataExportRecord, err error) {
	if id == "" {
		return record, nil
	}
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		err := currentTenantDataExports(pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord), tenantId).
			Fields("id, tenant_id, status, driver, path, object_key, COALESCE(storage_config_id, 0) AS storage_config_id, expires_at, expires_at > NOW() AS downloadable").
			Where(do.TenantBackupRecord{Id: id}).Scan(&record)
		if pgmodel.IsNoRows(err) {
			return nil
		}
		return err
	})
	return record, err
}
