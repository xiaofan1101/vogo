package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	systemstorage "vogo/internal/service/system/storage"
	"vogo/utility/snowflake"
)

type sTenantBackup struct{ start sync.Once }

type tenantBackupSnapshot struct {
	TenantId     string                     `json:"tenantId"`
	CreatedAt    string                     `json:"createdAt"`
	PublicTables map[string]json.RawMessage `json:"publicTables"`
	TenantTables map[string]json.RawMessage `json:"tenantTables"`
}

// tenantBackupStorageResult 是备份同步到存储后的定位；对象存储里的备份是私有对象，下载时临时签名，不保存公开地址。
type tenantBackupStorageResult struct {
	Driver    string
	ObjectKey string
}

type tenantBackupTransferRecord struct {
	TenantId  string `json:"tenant_id"`
	Status    string `json:"status"`
	Driver    string `json:"driver"`
	Path      string `json:"path"`
	ObjectKey string `json:"object_key"`
	// StorageConfigId 是文件同步到的存储配置，0 表示只存本地备份目录。
	StorageConfigId int64 `json:"storage_config_id"`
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
	// storageConfigId 是创建时选中的备份存放位置，0 表示只存本地备份目录。
	storageConfigId int64
	kind            string
	attempt         int
	lease           string
	// language 是数据导出说明文件的语言（发起导出的人的界面语言）；备份和归档不用。
	language i18n.Lang
}

var tenantBackupService = &sTenantBackup{}

func TenantBackup() *sTenantBackup {
	return tenantBackupService
}

var tenantBackupPublicArrayTables = []string{
	"tenant_renewal_record",
	"tenant_order",
	"tenant_payment",
	"tenant_refund",
	"tenant_invoice",
	"tenant_contract",
}

type tenantRestoreNaturalReference struct {
	ParentTable  string
	ParentColumn string
}

var tenantRestoreNaturalReferenceColumns = map[string]map[string]tenantRestoreNaturalReference{
	"sys_dict_data": {"dict_type": {ParentTable: "sys_dict_type", ParentColumn: "type"}},
}

func tenantBackupFileName(tenantId, backupId string, now time.Time) (string, error) {
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return "", err
	}
	if parsed, err := strconv.ParseInt(strings.TrimSpace(backupId), 10, 64); err != nil || parsed <= 0 {
		return "", inputerror.New(consts.CodeParamInvalid, "backup.job_id_invalid")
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
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return "", err
	}
	name := strings.TrimSpace(filepath.Base(localPath))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "", inputerror.New(consts.CodeParamInvalid, "backup.file_name_invalid")
	}
	return "tenant-backups/" + tenantId + "/" + name, nil
}

func validateTenantBackupDownloadPath(root, path string) (string, error) {
	root = strings.TrimSpace(root)
	path = strings.TrimSpace(path)
	if root == "" || path == "" {
		return "", inputerror.New(consts.CodeParamInvalid, "backup.file_path_invalid")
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
		return "", inputerror.New(consts.CodeNoPermission, "backup.download_forbidden")
	}
	return absPath, nil
}

// tenantBackupDownloadURLSeconds 是对象存储备份下载地址的有效期，与附件下载默认值一致。
const tenantBackupDownloadURLSeconds = 300

// currentBackupStorage 返回新备份和数据导出的存放位置：系统配置没有选存储配置时只存本地备份目录（返回 nil）。
func currentBackupStorage(ctx context.Context) (*systemstorage.BackupStorageTarget, error) {
	id, err := systemconfig.Config().TenantBackupStorageConfigId(ctx)
	if err != nil || id == 0 {
		return nil, err
	}
	target, err := systemstorage.LoadBackupStorageTarget(ctx, id)
	if err != nil {
		return nil, err
	}
	return &target, nil
}

// newExportJob 按当前的备份存放位置准备一个排队的任务；insert 在同一个事务里写记录，选了存储配置时把它标记为已使用。
func newExportJob(ctx context.Context, id, tenantId, path, kind string, insert func(ctx context.Context, tx gdb.TX, job tenantBackupExportJob) error) (tenantBackupExportJob, error) {
	target, err := currentBackupStorage(ctx)
	if err != nil {
		return tenantBackupExportJob{}, err
	}
	job := tenantBackupExportJob{id: id, tenantId: tenantId, path: path, driver: "local", kind: kind}
	if target != nil {
		job.driver, job.storageConfigId = target.Driver, target.Id
	}
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if target != nil {
			if err := systemstorage.MarkBackupStorageInUseTx(ctx, tx, *target); err != nil {
				return err
			}
		}
		return insert(ctx, tx, job)
	})
	return job, err
}

// storageConfigIdValue 把 0 换成 nil，让记录里的 storage_config_id 为 NULL（只存本地）。
func storageConfigIdValue(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (s *sTenantBackup) List(ctx context.Context, req *model.TenantBackupListInput) (*model.TenantBackupListOutput, error) {
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "tenantBackup", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := pgmodel.Public(ctx, dao.TenantBackupRecord).WhereIn("type", tenantBackupRecordTypes)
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
		Fields(`id, tenant_id, type, status, driver, COALESCE(substring(path from '[^/]+$'), '') AS file_name, size, error, remark, created_by, attempts,
		        COALESCE(to_char(started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS started_at,
		        COALESCE(to_char(finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS finished_at,
		        CASE WHEN status='queued' THEN COALESCE(to_char(next_attempt_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') ELSE '' END AS next_attempt_at,
		        COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
		        `+tenantBackupRestorableSQL+` AS restorable`).
		Order("created_at DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.TenantBackupItem{}
	}
	for i := range items {
		localizeTenantBackupItem(ctx, &items[i])
	}
	return &model.TenantBackupListOutput{Items: items, Total: total}, nil
}

// tenantBackupRestorableSQL 是列表里一份备份在租户这一侧能不能恢复：租户还在、数据没有清除也不在清除中（见 tenantRestoreTarget），
// 并且备份不早于租户这次开通（见 ensureBackupAfterTenantOpened）。不能恢复的只显示下载。
const tenantBackupRestorableSQL = `EXISTS (SELECT 1 FROM public.tenant t WHERE t.id = tenant_backup_record.tenant_id
		          AND t.archive_status NOT IN ('purging', 'purged') AND t.created_at <= tenant_backup_record.created_at)`

// localizeTenantBackupItem 按查看人的语言渲染系统写的文字：失败原因全部由系统写入（存编码）；备注只有删除前归档
// （type=archive）是系统写的，人工备份的备注是用户填写的内容，原样返回。没有登记的值原样返回。
func localizeTenantBackupItem(ctx context.Context, item *model.TenantBackupItem) {
	item.Error = i18n.T(ctx, item.Error, nil)
	if item.Type == "archive" {
		item.Remark = i18n.T(ctx, item.Remark, nil)
	}
}

func (s *sTenantBackup) Export(ctx context.Context, req *model.TenantBackupExportInput) (*model.TenantBackupExportOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return nil, err
	}
	if err := ensureBackupFieldAccess(ctx, false); err != nil {
		return nil, err
	}
	job, err := s.createExportJob(ctx, tenantBackupExportOptions{
		tenantId: req.TenantId, remark: req.Remark, backupType: "manual", createdBy: bizctx.UserID(ctx),
	})
	if err != nil {
		return nil, err
	}

	operlog.Record(ctx, "tenant_backup", "export", req.TenantId, nil, map[string]interface{}{"backupId": job.id, "path": job.path})
	return &model.TenantBackupExportOutput{Id: job.id, Size: 0, Status: "queued"}, nil
}

func (s *sTenantBackup) ExportArchive(ctx context.Context, tenantId, remark string) (*model.TenantBackupExportOutput, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return nil, err
	}
	job, err := s.createExportJob(ctx, tenantBackupExportOptions{
		tenantId: tenantId, remark: remark, backupType: "archive", createdBy: bizctx.UserID(ctx),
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
	return &model.TenantBackupExportOutput{Id: job.id, Size: size, Status: "success"}, nil
}

func (s *sTenantBackup) createExportJob(ctx context.Context, options tenantBackupExportOptions) (tenantBackupExportJob, error) {
	if err := tenantvalidation.ValidateTenantId(options.tenantId); err != nil {
		return tenantBackupExportJob{}, err
	}
	// 平台租户的备份里有全部平台管理员的密码哈希，恢复会回滚平台账号、角色和菜单：平台租户用数据库级备份保护。
	if err := tenantvalidation.RejectPlatformTenant(options.tenantId, "tenant.platform_tenant_cannot_export_backup"); err != nil {
		return tenantBackupExportJob{}, err
	}
	now := time.Now().UTC()
	backupId := fmt.Sprintf("%d", snowflake.GenID())
	root := datadir.Path(datadir.Backups)
	path, err := tenantBackupPath(root, options.tenantId, backupId, now)
	if err != nil {
		return tenantBackupExportJob{}, err
	}
	return newExportJob(ctx, backupId, options.tenantId, path, options.backupType, func(ctx context.Context, tx gdb.TX, job tenantBackupExportJob) error {
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Data(do.TenantBackupRecord{
			Id: job.id, TenantId: job.tenantId, Type: options.backupType, Status: "queued",
			Driver: job.driver, StorageConfigId: storageConfigIdValue(job.storageConfigId), Path: job.path,
			Remark: options.remark, CreatedBy: options.createdBy,
		}).Insert()
		return err
	})
}

func (s *sTenantBackup) Restore(ctx context.Context, req *model.TenantBackupRestoreInput) (*model.TenantBackupRestoreOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := ensureBackupFieldAccess(ctx, true); err != nil {
		return nil, err
	}
	record, err := loadTenantBackupRecordInShortTransaction(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, inputerror.New(consts.CodeParamInvalid, "backup.not_found_or_unfinished")
	}
	// 备份只能恢复回它所属的租户（2026-12-15 维护人定：不提供把旧数据恢复到新租户上），接口没有目标租户参数。
	tenantId := record.TenantId
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_restore_backup"); err != nil {
		return nil, err
	}
	if err := ensureBackupAfterTenantOpened(ctx, req.Id, tenantId); err != nil {
		return nil, err
	}
	// 数据已清除、正在清除的租户和不在了的备份文件发起时就拒绝；后台任务执行时还会再核对一遍。
	if _, err := loadTenantRestoreTarget(ctx, tenantId); err != nil {
		return nil, err
	}
	if _, err := os.Stat(record.Path); errors.Is(err, fs.ErrNotExist) {
		return nil, inputerror.Invalid("backup.file_not_found")
	}
	// 接口只登记恢复任务并让租户进入维护状态（只能看、不能改），由后台任务写回数据（见 tenant_restore_worker.go），不受请求超时限制。
	id, err := createTenantRestore(ctx, tenantId, req.Id)
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "tenant_backup", "restore", tenantId, nil, map[string]interface{}{"backupId": req.Id, "restoreId": id})
	wakeTenantRestoreWorker()
	return &model.TenantBackupRestoreOutput{Id: id, TenantId: tenantId, Status: tenantRestoreQueued}, nil
}

func (s *sTenantBackup) Download(ctx context.Context, id string) (model.TenantBackupDownloadOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	if err := ensureBackupFieldAccess(ctx, false); err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	record, err := loadTenantBackupRecordInShortTransaction(ctx, id)
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	if record.Path == "" {
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.not_found")
	}
	if record.Status != "success" {
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.download_unfinished")
	}
	output, err := resolveTenantBackupTransfer(ctx, record, filepath.Base(record.Path))
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	operlog.Record(ctx, "tenant_backup", "download", record.TenantId, nil, map[string]interface{}{"backupId": id})
	return output, nil
}

// resolveTenantBackupTransfer 返回已完成授权校验的备份或数据导出文件的下载方式：对象存储里的私有对象签一个
// 300 秒的临时地址，本地文件先确认仍在备份目录内再交给受控的文件下载。
func resolveTenantBackupTransfer(ctx context.Context, record tenantBackupTransferRecord, fileName string) (model.TenantBackupDownloadOutput, error) {
	if record.StorageConfigId > 0 && strings.TrimSpace(record.ObjectKey) != "" {
		target, err := systemstorage.LoadBackupStorageTarget(ctx, record.StorageConfigId)
		if err != nil {
			return model.TenantBackupDownloadOutput{}, err
		}
		signed, err := target.PresignDownload(ctx, record.ObjectKey, fileName, tenantBackupDownloadURLSeconds)
		if err != nil {
			return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_incomplete_download")
		}
		return model.TenantBackupDownloadOutput{Url: signed, FileName: fileName}, nil
	}
	root := datadir.Path(datadir.Backups)
	path, err := validateTenantBackupDownloadPath(root, record.Path)
	if err != nil {
		return model.TenantBackupDownloadOutput{}, err
	}
	if !gfile.Exists(path) {
		return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.file_not_found")
	}
	return model.TenantBackupDownloadOutput{Path: path, FileName: fileName}, nil
}

// tenantBackupRecordTypes 是平台备份管理处理的记录类型；租户数据导出（data_export）不能经平台备份入口列出、下载或恢复。
var tenantBackupRecordTypes = []string{"manual", "archive"}

func loadTenantBackupRecordInShortTransaction(ctx context.Context, id string) (record tenantBackupTransferRecord, err error) {
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("tenant_id, status, driver, path, object_key, COALESCE(storage_config_id, 0) AS storage_config_id").
			Where(do.TenantBackupRecord{Id: id}).WhereIn("type", tenantBackupRecordTypes).
			Scan(&record); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	return record, err
}

func (s *sTenantBackup) exportToPath(ctx context.Context, tenantId, path string, now time.Time) (int64, error) {
	snapshot, err := readTenantBackupSnapshot(ctx, tenantId, now)
	if err != nil {
		return 0, err
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return 0, err
	}
	return writeTenantBackupFile(ctx, path, raw)
}

// readTenantBackupSnapshot 在一个只读的 REPEATABLE READ 事务里读取租户的全部数据，备份和数据导出共用。
func readTenantBackupSnapshot(ctx context.Context, tenantId string, now time.Time) (tenantBackupSnapshot, error) {
	var snapshot tenantBackupSnapshot
	// A single database snapshot and explicit tenant RLS context are required even
	// when a background worker has no authenticated HTTP request context.
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew, Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx gdb.TX) error {
		var scope tenancy.ScopeInfo
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields(dao.Tenant.Columns().Id).
			Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").Scan(&scope); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if scope.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "tenant.not_found")
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantId); err != nil {
			return err
		}
		var err error
		snapshot, err = collectTenantBackupSnapshot(tx, tenantId, now)
		return err
	})
	return snapshot, err
}

func collectTenantBackupSnapshot(tx gdb.TX, tenantId string, now time.Time) (tenantBackupSnapshot, error) {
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
		return snapshot, inputerror.New(consts.CodeParamInvalid, "tenant.not_found")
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

	for _, table := range tenancy.TenantScopedTableNames() {
		qualified, err := tenancy.TenantQualifiedTable(table)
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

// syncTenantBackupObject 把本次尝试的文件上传到创建时选中的存储配置；没有选（0）时只存本地备份目录。
func syncTenantBackupObject(ctx context.Context, tenantId, localPath string, storageConfigId int64) (tenantBackupStorageResult, error) {
	if storageConfigId == 0 {
		return tenantBackupStorageResult{Driver: "local", ObjectKey: localPath}, nil
	}
	target, err := systemstorage.LoadBackupStorageTarget(ctx, storageConfigId)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	if !objectstore.IsDriver(target.Driver) {
		return tenantBackupStorageResult{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_not_object")
	}
	return putTenantBackupObject(ctx, target, tenantId, localPath)
}

// ensureBackupFitsSinglePut 确认备份文件不超过存储一次 PUT 能写入的上限（UCloud US3 为 1 GB，其余 5 GB）；
// 备份用一次 PUT 上传，超过时在上传前给出明确原因，不等存储拒绝。
func ensureBackupFitsSinglePut(driver string, size int64) error {
	if limit := objectstore.MaxSinglePut(driver); size > limit {
		return inputerror.New(consts.CodeParamInvalid, "storage.object_too_large", i18n.Params{"max": limit >> 30})
	}
	return nil
}

// openTenantBackupUpload 打开待上传的备份或导出文件，返回大小和内容类型；上传时以文件为请求体流式发送。
func openTenantBackupUpload(localPath string) (*os.File, int64, string, error) {
	file, err := os.Open(localPath)
	if err != nil {
		return nil, 0, "", err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, "", err
	}
	contentType := "application/json"
	if filepath.Ext(localPath) == ".zip" {
		contentType = "application/zip"
	}
	return file, info.Size(), contentType, nil
}

// putTenantBackupObject 把备份或导出文件一次上传到备份存放位置（经对象存储 SDK），对象键按租户隔离。
func putTenantBackupObject(ctx context.Context, target systemstorage.BackupStorageTarget, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, size, contentType, err := openTenantBackupUpload(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer body.Close()
	if err := ensureBackupFitsSinglePut(target.Driver, size); err != nil {
		return tenantBackupStorageResult{}, err
	}
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	if err := target.Put(ctx, key, body, size, contentType); err != nil {
		return tenantBackupStorageResult{}, err
	}
	return tenantBackupStorageResult{Driver: target.Driver, ObjectKey: key}, nil
}

// restoreFromPath 把备份恢复回它所属的租户（在用，或已删除、数据还没清除）：租户自己的业务数据回到备份时的样子，
// 日志、会员数据、平台维护的订单等记录保持恢复前的现状。返回账号名撞上、换了名字的管理员。finishTx 在恢复事务提交前执行
// （后台任务在这里核对租约、记下成功并解除维护），和写回的数据一起提交。
func (s *sTenantBackup) restoreFromPath(ctx context.Context, path, tenantId string, finishTx func(context.Context, gdb.TX, tenantRestoreResult) error) ([]adminRename, error) {
	// 读备份文件之前先看租户的状态：数据已清除、正在清除时不用读文件就能拒绝。
	target, err := loadTenantRestoreTarget(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		// 与下载一致：记录还在、文件已经不在（被运维清理或共享卷没挂上）时告诉操作人文件不存在。
		return nil, inputerror.Invalid("backup.file_not_found")
	}
	if err != nil {
		return nil, err
	}
	var snapshot tenantBackupSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.TenantId != tenantId {
		return nil, inputerror.New(consts.CodeParamInvalid, "backup.tenant_mismatch")
	}
	if tenantRow := snapshot.PublicTables["tenant"]; len(tenantRow) == 0 || string(tenantRow) == "{}" {
		return nil, inputerror.New(consts.CodeParamInvalid, "backup.tenant_metadata_missing")
	}
	if err = validateEmployeeRestoreLinks(snapshot.TenantTables); err != nil {
		return nil, err
	}
	if err = validateTenantRestoreNaturalReferences(snapshot.TenantTables); err != nil {
		return nil, err
	}

	tables := snapshot.TenantTables
	backupAvatars, err := dropMemberRestore(tables)
	if err != nil {
		return nil, err
	}
	dropAttachmentChunkUploadRestore(tables)
	dropLogRestore(tables)
	dropAdminSecurityRestore(tables)
	if err := prepareFlowRestore(tables); err != nil {
		return nil, err
	}
	if err := prepareIdentityRestore(tables); err != nil {
		return nil, err
	}
	if err := prepareNotificationRestore(tables); err != nil {
		return nil, err
	}
	if err := prepareManagedAPIRestore(ctx, tables); err != nil {
		return nil, err
	}
	// 菜单和授权恢复后按租户现在的套餐重新同步，不能超出套餐；套餐缺失时拒绝恢复。删除套餐时会检查归档未清除的租户，
	// 所以已删除、数据还没清除的租户的套餐还在。
	if restoredMenuSync == nil {
		return nil, inputerror.New(consts.CodeParamInvalid, "backup.menu_sync_unavailable")
	}
	syncMenus, err := restoredMenuSync(ctx, tenantId, target.PackageId)
	if err != nil {
		return nil, err
	}

	var result tenantRestoreResult
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = applyTenantRestoreTx(ctx, tx, tenantRestoreWrite{
			tenantId: tenantId, tables: tables, backupAvatars: backupAvatars, syncMenus: syncMenus,
		})
		if err != nil {
			return err
		}
		return finishTx(ctx, tx, result)
	}); err != nil {
		return nil, err
	}
	// 恢复后全部管理员要重新登录：会话版本已在事务里换新，提交后再清在线会话缓存（和踢下线一样）。
	for _, userId := range result.expiredAdmins {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, userId)
	}
	return result.renamedAdmins, nil
}

// restoredMenuSync 由租户模块注册：在恢复事务外读取套餐和平台菜单模板，返回在恢复事务内执行的菜单同步。
// 恢复事务里已切换到目标租户的数据范围，读不到平台租户的菜单模板，所以分两步。
var restoredMenuSync func(ctx context.Context, tenantId, packageId string) (func(context.Context, gdb.TX) error, error)

// RegisterRestoredMenuSync 注册恢复后的菜单同步，只能注册一次。
func RegisterRestoredMenuSync(fn func(ctx context.Context, tenantId, packageId string) (func(context.Context, gdb.TX) error, error)) {
	if fn == nil || restoredMenuSync != nil {
		panic("invalid restored menu sync registration")
	}
	restoredMenuSync = fn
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

// restoreTenantMetadataTx 锁住租户行，核对租户还能恢复（loadTenantRestoreTarget 之后清除任务可能开始或做完了清除），
// 再清掉删除状态：已删除、数据还没清除的租户恢复后回到正常状态，在用的租户不变。
func restoreTenantMetadataTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	var target tenantRestoreTarget
	if err := tx.Ctx(ctx).Raw(`
		SELECT id,archive_status FROM public.tenant WHERE id=$1 FOR UPDATE
	`, tenantId).Scan(&target); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if err := target.restoreRejection(); err != nil {
		return err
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
	`, tenantId)
	return restoredDomainConflict(err)
}

// restoredDomainConflict 把恢复租户时撞上域名唯一索引的报错换成可以告诉操作人的编码：租户删除后，原来的域名可能已被别的租户使用。
func restoredDomainConflict(err error) error {
	if tenantvalidation.IsDomainConflict(err) {
		return inputerror.New(consts.CodeParamInvalid, "backup.tenant_domain_taken")
	}
	return err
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
