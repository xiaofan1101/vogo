package backup

import (
	"context"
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
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	systemstorage "vogo/internal/service/system/storage"
	"vogo/utility/snowflake"
)

type TenantBackupService struct{ start sync.Once }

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
	// lockTx 在写记录的同一个事务里先执行（删除前归档在这里拿租户的任务锁、核对能删除）。
	lockTx func(ctx context.Context, tx gdb.TX) error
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
	// progress 是人工备份、删除前归档的断点（见 backup_resume.go），领取时从记录上读出。
	progress string
}

var tenantBackupService = &TenantBackupService{}

func Default() *TenantBackupService { return tenantBackupService }

var tenantBackupPublicArrayTables = []string{
	"tenant_renewal_record",
	"tenant_order",
	"tenant_payment",
	"tenant_refund",
	"tenant_invoice",
	"tenant_contract",
}

func tenantBackupFileName(tenantId, backupId string, now time.Time) (string, error) {
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return "", err
	}
	if parsed, err := strconv.ParseInt(strings.TrimSpace(backupId), 10, 64); err != nil || parsed <= 0 {
		return "", inputerror.New(consts.CodeParamInvalid, "backup.job_id_invalid")
	}
	return fmt.Sprintf("%s-%s-%s.zip", tenantId, now.UTC().Format("20060102150405"), backupId), nil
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
	id, err := configSvc.TenantBackupStorageConfigId(ctx)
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

func (s *TenantBackupService) List(ctx context.Context, req *model.TenantBackupListInput) (*model.TenantBackupListOutput, error) {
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
		        COALESCE((SELECT t.name FROM public.tenant t WHERE t.id = tenant_backup_record.tenant_id), '') AS tenant_name,
		        `+tenantBackupRestorableSQL+` AS restorable`).
		Order(listfilter.Order(ctx, "tenantBackup", "tenant_backup_record.", "tenant_backup_record.created_at DESC, tenant_backup_record.id DESC")).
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

func (s *TenantBackupService) Export(ctx context.Context, req *model.TenantBackupExportInput) (*model.TenantBackupExportOutput, error) {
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
		// 2026-12-16 维护人定：备份要先把租户设为维护，维护期间数据不变，备份不用长事务、可以断点续做。
		lockTx: func(ctx context.Context, tx gdb.TX) error { return lockTenantTaskStartTx(ctx, tx, req.TenantId) },
	})
	if err != nil {
		return nil, err
	}

	operlog.Record(ctx, "tenant_backup", "export", req.TenantId, nil, map[string]interface{}{"backupId": job.id, "path": job.path})
	return &model.TenantBackupExportOutput{Id: job.id, Size: 0, Status: "queued"}, nil
}

// QueueArchive 为删除租户排一条删除前归档（type=archive），返回归档编号，不等归档完成。租户要单独设了维护、没有别的备份、归档或恢复
// （lockTenantArchiveTx）。后台备份任务领取执行；归档成功后才能删除租户（PrepareTenantDeleteTx）。
func (s *TenantBackupService) QueueArchive(ctx context.Context, tenantId string) (string, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return "", err
	}
	job, err := s.createExportJob(ctx, tenantBackupExportOptions{
		// 归档记录的备注存编码，备份列表按查看人的语言渲染。
		tenantId: tenantId, remark: "backup.archive_remark_before_delete", backupType: "archive", createdBy: bizctx.UserID(ctx),
		lockTx: func(ctx context.Context, tx gdb.TX) error { return lockTenantArchiveTx(ctx, tx, tenantId) },
	})
	return job.id, err
}

// PrepareTenantDeleteTx 在删除租户的事务里拿租户的任务锁并核对能删除：单独设了维护、没有别的任务，并且有这次维护开始之后完成的
// 删除前归档（维护期间租户只读，这份归档就是现在的完整数据），返回这份归档的编号。中间解除过维护又重新设的，要重新归档。
func (s *TenantBackupService) PrepareTenantDeleteTx(ctx context.Context, tx gdb.TX, tenantId string) (string, error) {
	if err := lockTenantArchiveTx(ctx, tx, tenantId); err != nil {
		return "", err
	}
	archive, err := tx.GetValue(`SELECT r.id FROM public.tenant_backup_record r
		  JOIN public.tenant_maintenance m ON m.tenant_id = r.tenant_id
		 WHERE r.tenant_id = $1 AND r.type = 'archive' AND r.status = 'success' AND r.created_at >= m.started_at
		 ORDER BY r.created_at DESC LIMIT 1`, tenantId)
	if err != nil {
		return "", err
	}
	if archive.IsEmpty() {
		return "", inputerror.Invalid("tenant.delete_requires_archive")
	}
	return archive.String(), nil
}

func (s *TenantBackupService) createExportJob(ctx context.Context, options tenantBackupExportOptions) (tenantBackupExportJob, error) {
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
	job, err := newExportJob(ctx, backupId, options.tenantId, path, options.backupType, func(ctx context.Context, tx gdb.TX, job tenantBackupExportJob) error {
		if options.lockTx != nil {
			if err := options.lockTx(ctx, tx); err != nil {
				return err
			}
		}
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Data(do.TenantBackupRecord{
			Id: job.id, TenantId: job.tenantId, Type: options.backupType, Status: "queued",
			Driver: job.driver, StorageConfigId: storageConfigIdValue(job.storageConfigId), Path: job.path,
			Remark: options.remark, CreatedBy: options.createdBy,
		}).Insert()
		return err
	})
	if isUniqueConflict(err, "uk_tenant_backup_unfinished") {
		return job, inputerror.Invalid(tenantTaskInProgressKey)
	}
	return job, err
}

func (s *TenantBackupService) Restore(ctx context.Context, req *model.TenantBackupRestoreInput) (*model.TenantBackupRestoreOutput, error) {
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

func (s *TenantBackupService) Download(ctx context.Context, id string) (model.TenantBackupDownloadOutput, error) {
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

// tenantBackupPartSize 是超过一次 PUT 上限的文件分片上传时每片的大小：64 MB 一片，S3 一次分片上传最多 10000 片，单个文件最大 640 GB。
// 测试里改小，验证分片上传。
var tenantBackupPartSize int64 = 64 << 20

// tenantBackupSinglePutLimit 返回存储一次 PUT 能写入的上限；测试里改小，验证分片上传。
var tenantBackupSinglePutLimit = objectstore.MaxSinglePut

// tenantBackupMaxParts 是一次分片上传最多的片数（S3 和各家兼容接口的上限）。
const tenantBackupMaxParts = 10000

// putTenantBackupObject 把备份或导出文件上传到备份存放位置（经对象存储 SDK），对象键按租户隔离。不超过存储一次 PUT 的上限
// （UCloud US3 为 1 GB，其余 5 GB）时一次上传，超过时分片上传。
func putTenantBackupObject(ctx context.Context, target systemstorage.BackupStorageTarget, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, err := os.Open(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer body.Close()
	info, err := body.Stat()
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	size, heartbeat := info.Size(), backupHeartbeatFrom(ctx)
	switch {
	case size <= tenantBackupSinglePutLimit(target.Driver):
		err = target.Put(ctx, key, heartbeatReadSeeker{ReadSeeker: body, heartbeat: heartbeat}, size, tenantBackupContentType)
	case size > tenantBackupPartSize*tenantBackupMaxParts:
		err = inputerror.Invalid("storage.object_too_large", i18n.Params{"max": tenantBackupPartSize * tenantBackupMaxParts >> 30})
	default:
		err = target.PutMultipart(ctx, key, heartbeatReaderAt{ReaderAt: body, heartbeat: heartbeat}, size, tenantBackupContentType, tenantBackupPartSize)
	}
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	return tenantBackupStorageResult{Driver: target.Driver, ObjectKey: key}, nil
}

// tenantBackupContentType 是备份和数据导出文件的内容类型：两者都是 zip。
const tenantBackupContentType = "application/zip"

// restoreFromPath 把备份恢复回它所属的租户（在用，或已删除、数据还没清除）：租户自己的业务数据回到备份时的样子，
// 日志、会员数据、平台维护的订单等记录保持恢复前的现状。返回账号名撞上、换了名字的管理员。finishTx 在恢复事务提交前执行
// （后台任务在这里核对租约、记下成功并解除维护），和写回的数据一起提交。
func (s *TenantBackupService) restoreFromPath(ctx context.Context, path, tenantId string, finishTx func(context.Context, gdb.TX, tenantRestoreResult) error) ([]adminRename, error) {
	// 读备份文件之前先看租户的状态：数据已清除、正在清除时不用读文件就能拒绝。
	target, err := loadTenantRestoreTarget(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	archive, err := openBackupArchive(path, tenantId)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	source, err := prepareTenantRestore(archive)
	if err != nil {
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
		result, err = applyTenantRestoreTx(ctx, tx, tenantRestoreWrite{tenantId: tenantId, source: source, flow: newRestoreFlowRewrite(time.Now()), syncMenus: syncMenus})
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

var configSvc = systemconfig.New()
