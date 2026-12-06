package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/operlog"
	"vogo/internal/relations"
	"vogo/internal/security/agentsecret"
	"vogo/internal/security/jobpayload"
	commerceservice "vogo/internal/service/commerce"
	notificationchannel "vogo/internal/service/notification/channel"
	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/snapshot"
	"vogo/internal/tenancy"
	tenantvalidation "vogo/internal/tenancy/validation"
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
	Raw       json.RawMessage
	PackageId string
}

type tenantRestoreRewriter struct {
	oldTenantId        string
	newTenantId        string
	nextId             func() int64
	idMaps             map[string]map[string]interface{}
	jobPayloadKey      []byte
	agentSecretKeyring agentsecret.Keyring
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
func currentBackupStorage(ctx context.Context) (*systemservice.BackupStorageTarget, error) {
	id, err := systemconfig.Config().TenantBackupStorageConfigId(ctx)
	if err != nil || id == 0 {
		return nil, err
	}
	target, err := systemservice.LoadBackupStorageTarget(ctx, id)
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
			if err := systemservice.MarkBackupStorageInUseTx(ctx, tx, *target); err != nil {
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
		model := dbmodel.Public(ctx, dao.TenantBackupRecord).WhereIn("type", tenantBackupRecordTypes)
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
		        COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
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
	backupId := fmt.Sprintf("%d", utility.GenID())
	root := g.Cfg().MustGet(ctx, "tenant.backup.path", "./storage/backups").String()
	path, err := tenantBackupPath(root, options.tenantId, backupId, now)
	if err != nil {
		return tenantBackupExportJob{}, err
	}
	return newExportJob(ctx, backupId, options.tenantId, path, options.backupType, func(ctx context.Context, tx gdb.TX, job tenantBackupExportJob) error {
		_, err := dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Data(do.TenantBackupRecord{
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
	targetTenantId := strings.TrimSpace(req.TenantId)
	if targetTenantId == "" {
		targetTenantId = record.TenantId
	}
	if err := tenantvalidation.ValidateTenantId(targetTenantId); err != nil {
		return nil, err
	}
	for _, tenantId := range []string{record.TenantId, targetTenantId} {
		if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_restore_backup"); err != nil {
			return nil, err
		}
	}
	if err := s.restoreFromPath(ctx, record.Path, record.TenantId, targetTenantId, req.Name); err != nil {
		return nil, err
	}
	operlog.Record(ctx, "tenant_backup", "restore", targetTenantId, nil, map[string]interface{}{"backupId": req.Id})
	// 恢复会覆盖租户的系统参数、字典和所属套餐，相关缓存要重新读取。
	systemconfig.Config().InvalidatePublicProfile(ctx, targetTenantId)
	systemservice.InvalidateDictOptions(ctx, targetTenantId)
	return &model.TenantBackupRestoreOutput{TenantId: targetTenantId}, nil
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
		target, err := systemservice.LoadBackupStorageTarget(ctx, record.StorageConfigId)
		if err != nil {
			return model.TenantBackupDownloadOutput{}, err
		}
		signed, err := systemservice.PresignObjectDownloadURL(target.Driver, strings.TrimRight(target.Endpoint, "/"), target.Bucket, record.ObjectKey,
			target.Region, target.AccessKey, target.SecretKey, fileName, tenantBackupDownloadURLSeconds, time.Now().UTC())
		if err != nil {
			return model.TenantBackupDownloadOutput{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_incomplete_download")
		}
		return model.TenantBackupDownloadOutput{Url: signed, FileName: fileName}, nil
	}
	root := g.Cfg().MustGet(ctx, "tenant.backup.path", "./storage/backups").String()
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
		if err := dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("tenant_id, status, driver, path, object_key, COALESCE(storage_config_id, 0) AS storage_config_id").
			Where(do.TenantBackupRecord{Id: id}).WhereIn("type", tenantBackupRecordTypes).
			Scan(&record); err != nil && !dbmodel.IsNoRows(err) {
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
		if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields(dao.Tenant.Columns().Id).
			Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").Scan(&scope); err != nil && !dbmodel.IsNoRows(err) {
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
	target, err := systemservice.LoadBackupStorageTarget(ctx, storageConfigId)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	switch target.Driver {
	case "s3", "minio":
		return putTenantBackupS3Object(ctx, target, tenantId, localPath)
	case "oss":
		return putTenantBackupOssObject(ctx, target, tenantId, localPath)
	default:
		return tenantBackupStorageResult{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_not_object")
	}
}

// tenantBackupObjectClient 返回上传备份对象用的 HTTP 客户端（受出站地址策略保护）；测试替换成能连本机假对象存储的客户端。
var tenantBackupObjectClient = systemservice.AttachmentOutboundHTTPClient

// tenantBackupMaxObjectPutBytes 是对象存储单次 PUT 的上限（S3、OSS 均为 5 GB）；更大的文件需要分片上传，目前不支持。
const tenantBackupMaxObjectPutBytes int64 = 5 << 30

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
	if info.Size() > tenantBackupMaxObjectPutBytes {
		_ = file.Close()
		return nil, 0, "", fmt.Errorf("文件 %d 字节，超过对象存储单次上传上限 5 GB", info.Size())
	}
	contentType := "application/json"
	if filepath.Ext(localPath) == ".zip" {
		contentType = "application/zip"
	}
	return file, info.Size(), contentType, nil
}

// fileSHA256 流式计算文件摘要后回到文件开头，供 S3 签名使用。
func fileSHA256(file *os.File) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func putTenantBackupS3Object(ctx context.Context, target systemservice.BackupStorageTarget, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, size, contentType, err := openTenantBackupUpload(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer body.Close()
	payloadHash, err := fileSHA256(body)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	endpoint, bucket, region := strings.TrimRight(target.Endpoint, "/"), target.Bucket, target.Region
	accessKey, secretKey := target.AccessKey, target.SecretKey
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return tenantBackupStorageResult{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_s3_incomplete")
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, systemservice.EscapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, body)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	httpReq.ContentLength = size
	httpReq.Header.Set("Content-Type", contentType)
	systemservice.SignS3RequestWithPayloadSHA256(httpReq, payloadHash, region, accessKey, secretKey, time.Now().UTC())
	client, err := tenantBackupObjectClient(ctx)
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
	return tenantBackupStorageResult{Driver: target.Driver, ObjectKey: key}, nil
}

func putTenantBackupOssObject(ctx context.Context, target systemservice.BackupStorageTarget, tenantId, localPath string) (tenantBackupStorageResult, error) {
	body, size, contentType, err := openTenantBackupUpload(localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	defer body.Close()
	key, err := tenantBackupObjectKey(tenantId, localPath)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	endpoint, bucket := strings.TrimRight(target.Endpoint, "/"), target.Bucket
	accessKey, secretKey := target.AccessKey, target.SecretKey
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return tenantBackupStorageResult{}, inputerror.New(consts.CodeParamInvalid, "backup.storage_oss_incomplete")
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, systemservice.EscapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, body)
	if err != nil {
		return tenantBackupStorageResult{}, err
	}
	httpReq.ContentLength = size
	httpReq.Header.Set("Content-Type", contentType)
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	systemservice.SignOssRequest(httpReq, bucket, key, contentType, date, accessKey, secretKey)
	client, err := tenantBackupObjectClient(ctx)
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
	return tenantBackupStorageResult{Driver: "oss", ObjectKey: key}, nil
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
		return inputerror.New(consts.CodeParamInvalid, "backup.tenant_mismatch")
	}
	if err = validateEmployeeRestoreLinks(snapshot.TenantTables); err != nil {
		return err
	}
	if err = validateTenantRestoreNaturalReferences(snapshot.TenantTables); err != nil {
		return err
	}

	metadata, err := buildRestoredTenantMetadata(ctx, sourceTenantId, targetTenantId, targetName, snapshot.PublicTables["tenant"])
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
		tenantTables, err = rewriter.rewriteTableSet(snapshot.TenantTables, tenancy.TenantScopedTableNames())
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
	if err := prepareManagedAPIRestore(ctx, tenantTables); err != nil {
		return err
	}
	// 同租户恢复只回滚租户自己的业务数据：配额覆盖和订单、支付、退款、发票、合同等交易记录由平台维护，不跟着回滚。
	// 菜单和授权恢复后按租户的套餐重新同步（同租户按当前套餐，恢复成新租户按备份里的套餐），不能超出套餐；套餐缺失时拒绝恢复。
	sameTenant := sourceTenantId == targetTenantId
	if restoredMenuSync == nil {
		return inputerror.New(consts.CodeParamInvalid, "backup.menu_sync_unavailable")
	}
	packageId := metadata.PackageId
	if sameTenant {
		current, err := dbmodel.Public(ctx, dao.Tenant).Where(do.Tenant{Id: targetTenantId}).Value(dao.Tenant.Columns().PackageId)
		if err != nil {
			return err
		}
		packageId = current.String()
	}
	syncMenus, err := restoredMenuSync(ctx, targetTenantId, packageId)
	if err != nil {
		return err
	}

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := restoreTenantMetadataTx(ctx, tx, sourceTenantId, targetTenantId, metadata.Raw); err != nil {
			return err
		}

		for _, table := range tenantBackupPublicArrayTables {
			rawRows, ok := publicTables[table]
			if !ok || sameTenant {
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

		if err := tenancy.SetTenantScopeTx(ctx, tx, targetTenantId); err != nil {
			return err
		}
		for _, table := range tenancy.TenantScopedTableNames() {
			rawRows, ok := tenantTables[table]
			if !ok {
				continue
			}
			qualified, err := tenancy.TenantQualifiedTable(table)
			if err != nil {
				return err
			}
			deleteSQL, args := fmt.Sprintf("DELETE FROM %s WHERE tenant_id = $1", qualified), []any{targetTenantId}
			if table == "sys_config" {
				// 恢复不回滚认证状态：会员短信登录配置保留目标租户现有的值，备份里的旧值已在 prepareMemberAuthRestore 去掉。
				deleteSQL, args = deleteSQL+" AND key <> $2", append(args, systemconfig.MemberSMSLoginKey)
			}
			if _, err := tx.ExecContext(ctx, deleteSQL, args...); err != nil {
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
		if err := restoreManagedAPILocatorsTx(ctx, tx, targetTenantId, tenantTables); err != nil {
			return err
		}
		return syncMenus(ctx, tx)
	})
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
		rows, err := snapshot.DecodeRestoreRows(raw)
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
				if snapshot.StringFromJSON(parent["deleted_at"]) != "" {
					continue
				}
				if value := snapshot.StringFromJSON(parent[relation.ParentColumn]); value != "" {
					parentValues[value] = struct{}{}
				}
			}
			for _, child := range children {
				if snapshot.StringFromJSON(child["deleted_at"]) != "" {
					continue
				}
				value := snapshot.StringFromJSON(child[childColumn])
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
		return inputerror.New(consts.CodeParamInvalid, "backup.tenant_metadata_missing")
	}
	var existing struct {
		Id            string `json:"id"`
		ArchiveStatus string `json:"archive_status"`
	}
	if err := tx.Ctx(ctx).Raw(`
		SELECT id,archive_status FROM public.tenant WHERE id=$1 FOR UPDATE
	`, targetTenantId).Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if sourceTenantId != targetTenantId && existing.Id != "" {
		return inputerror.New(consts.CodeParamInvalid, "backup.target_tenant_exists")
	}
	if existing.Id == "" {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant
			SELECT * FROM jsonb_populate_record(NULL::public.tenant, $1::jsonb)
		`, string(rawTenant))
		return restoredDomainConflict(err)
	}
	if existing.ArchiveStatus == "purging" {
		return inputerror.New(consts.CodeParamInvalid, "backup.tenant_purging")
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
	return restoredDomainConflict(err)
}

// restoredDomainConflict 把恢复租户时撞上域名唯一索引的报错换成可以告诉操作人的编码：租户删除后，原来的域名可能已被别的租户使用。
func restoredDomainConflict(err error) error {
	if tenantvalidation.IsDomainConflict(err) {
		return inputerror.New(consts.CodeParamInvalid, "backup.tenant_domain_taken")
	}
	return err
}

// buildRestoredTenantMetadata 生成恢复后的租户行。恢复成另一个租户且没填新名称时，名称用「原名称（恢复）」，
// 后缀按发起恢复的平台管理员的界面语言写入：写进去之后就是租户名称数据，可以再改，读出不翻译。
func buildRestoredTenantMetadata(ctx context.Context, sourceTenantId, targetTenantId, targetName string, rawTenant json.RawMessage) (restoredTenantMetadata, error) {
	if len(rawTenant) == 0 || string(rawTenant) == "{}" {
		return restoredTenantMetadata{}, inputerror.New(consts.CodeParamInvalid, "backup.tenant_metadata_missing")
	}
	var row map[string]interface{}
	if err := json.Unmarshal(rawTenant, &row); err != nil {
		return restoredTenantMetadata{}, err
	}

	if sourceTenantId != targetTenantId {
		row["id"] = targetTenantId
		if name := strings.TrimSpace(targetName); name != "" {
			row["name"] = name
		} else if oldName := strings.TrimSpace(snapshot.StringFromJSON(row["name"])); oldName != "" {
			row["name"] = i18n.T(ctx, "backup.restored_tenant_name", i18n.Params{"name": oldName})
		} else {
			row["name"] = targetTenantId
		}
		row["domain"] = ""
	}

	row["deleted_by"] = nil
	row["deleted_at"] = nil
	row["archive_status"] = "active"
	row["archived_at"] = nil
	row["purge_after"] = nil
	row["updated_at"] = time.Now().UTC().Format(time.RFC3339)

	raw, err := json.Marshal(row)
	if err != nil {
		return restoredTenantMetadata{}, err
	}
	return restoredTenantMetadata{Raw: raw, PackageId: snapshot.StringFromJSON(row["package_id"])}, nil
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
		rows, err := snapshot.DecodeRestoreRows(rawRows)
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
	rows, err := snapshot.DecodeRestoreRows(rawRows)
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
		if !ok || snapshot.IsZeroRestoreRef(oldId) {
			continue
		}
		key, ok := snapshot.RestoreRefKey(oldId)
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
	refs := relations.TenantRestoreReferenceColumns[table]
	for _, row := range rows {
		// A backup is not proof of current directory membership or a reusable login challenge.
		if table == "admin_identity_source" {
			row["status"] = 2
			row["version"] = snapshot.RestoreInt64(row["version"]) + 1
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
			row["error_message"] = identityRestoreSyncRunMessage
		}

		for column, refTable := range refs {
			value, exists := row[column]
			if !exists || snapshot.IsZeroRestoreRef(value) {
				continue
			}
			if restoreReferenceWillBeCleared(table, column, row) {
				continue
			}
			newValue, ok := r.lookupReference(refTable, value)
			if !ok {
				// Delivery snapshots outlive deleted notices and accounts. Drop
				// missing references when cloning instead of retaining old tenant IDs.
				if table == "notification_delivery" || relations.FlowSnapshotReferences[table+"."+column] {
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
				settings := snapshot.RestoreJSONObject(value)
				if value := settings["smsTemplateId"]; !snapshot.IsZeroRestoreRef(value) {
					if mapped, ok := r.lookupReference("sms_template", value); ok {
						settings["smsTemplateId"] = mapped
					} else {
						settings["smsTemplateId"] = int64(0)
					}
				}
				row[column] = settings
			}
		}
		if snapshot.StringFromJSON(row["channel"]) == "inbox" {
			if table == "job_alert_rule" {
				receivers := snapshot.RestoreStringSlice(row["receivers"])
				for i, receiver := range receivers {
					value, ok := r.lookupReference("admin_user", receiver)
					if !ok {
						return fmt.Errorf("restore inbox rule receiver is missing")
					}
					receivers[i] = snapshot.StringFromJSON(value)
				}
				row["receivers"] = receivers
			} else if table == "job_alert_event" {
				value, ok := r.lookupReference("admin_user", row["receiver"])
				if !ok {
					value = int64(0)
				}
				row["receiver"] = snapshot.StringFromJSON(value)
			}
		}
		if table == "auth_session_version" {
			var refTable string
			switch snapshot.StringFromJSON(row["principal_type"]) {
			case "admin":
				refTable = "admin_user"
			case "member":
				refTable = "tenant_member"
			default:
				return fmt.Errorf("restore auth_session_version has invalid principal_type %q", snapshot.StringFromJSON(row["principal_type"]))
			}
			newValue, ok := r.lookupReference(refTable, row["principal_id"])
			if !ok {
				return fmt.Errorf("restore auth_session_version.principal_id references missing %s row %v", refTable, row["principal_id"])
			}
			row["principal_id"] = newValue
		}
		if table == "admin_user" || table == "tenant_member" {
			clearRestoredAccountMfa(row)
			if postIds, ok := row["post_ids"].(string); ok {
				rewritten, err := r.rewriteCSVReferences("admin_post", postIds)
				if err != nil {
					return fmt.Errorf("restore admin_user.post_ids: %w", err)
				}
				row["post_ids"] = rewritten
			}
		}
		if table == "admin_notice" && snapshot.StringFromJSON(row["target_type"]) == "users" {
			rewritten, err := r.rewriteJSONReferences("admin_user", row["target_ids"])
			if err != nil {
				return fmt.Errorf("restore admin_notice.target_ids: %w", err)
			}
			row["target_ids"] = rewritten
		}
		if table == "tenant_member_notice" {
			var refTable string
			switch snapshot.StringFromJSON(row["target_type"]) {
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
			if orderNo := strings.TrimSpace(snapshot.StringFromJSON(row["order_no"])); orderNo != "" {
				row["order_no"] = restoreUniqueText(orderNo, r.newTenantId, 64)
			}
		}
		if table == "tenant_payment" {
			if tradeNo := strings.TrimSpace(snapshot.StringFromJSON(row["provider_trade_no"])); tradeNo != "" {
				tradeNo = restoreUniqueText(tradeNo, r.newTenantId, 128)
				row["provider_trade_no"] = tradeNo
				if callbackId, err := commerceservice.NormalizePaymentCallbackKey(snapshot.StringFromJSON(row["provider"]), tradeNo); err == nil {
					row["callback_id"] = callbackId
				}
			} else if callbackId := strings.TrimSpace(snapshot.StringFromJSON(row["callback_id"])); callbackId != "" {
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
			settings := snapshot.RestoreJSONObject(row["settings"])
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
		if table == "job_execution" && restoreJobExecutionActive(snapshot.StringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["timeout_at"] = nil
			row["progress"] = 100
		}
		if table == "job_execution_shard" && restoreJobExecutionActive(snapshot.StringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["preferred_agent_id"] = 0
			row["assigned_agent_id"] = 0
		}
		if table == "job_execution_attempt" && restoreJobExecutionActive(snapshot.StringFromJSON(row["status"])) {
			row["status"] = "cancelled"
			row["finished_at"] = time.Now().UTC().Format(time.RFC3339)
			row["agent_id"] = 0
			row["lease_expires_at"] = nil
		}
	}
	return nil
}

func restoreReferenceWillBeCleared(table, column string, row map[string]interface{}) bool {
	if !restoreJobExecutionActive(snapshot.StringFromJSON(row["status"])) {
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
			entityID := snapshot.RestoreInt64(row["id"])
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
		entityID := snapshot.RestoreInt64(row["id"])
		switch table {
		case "admin_external_identity":
			payload := snapshot.RestoreJSONObject(row["snapshot"])
			if len(payload) == 0 {
				continue
			}
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, systemservice.IdentityEmployeePurpose, payload)
			if err != nil {
				return err
			}
			row["snapshot"] = plain
		case "admin_identity_source", "admin_identity_sync_run", "notification_channel", "notification_delivery":
			column, purpose := "settings", notificationchannel.NotificationChannelPurpose
			if table == "admin_identity_source" {
				purpose = systemservice.IdentityConfigPurpose
			}
			if table == "admin_identity_sync_run" {
				column, purpose = "snapshot", systemservice.IdentitySnapshotPurpose
			}
			if table == "notification_delivery" {
				column, purpose = "payload", notificationchannel.NotificationPayloadPurpose
			}
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, purpose, snapshot.RestoreJSONObject(row[column]))
			if err != nil {
				return err
			}
			row[column] = plain
		case "job_definition":
			plain, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeJobHandlerParams, snapshot.RestoreJSONObject(row["handler_params"]))
			if err != nil {
				return fmt.Errorf("decrypt source job definition %d: %w", entityID, err)
			}
			row["handler_params"] = plain
		case "job_execution":
			jobID := snapshot.RestoreInt64(row["job_id"])
			definition := snapshot.RestoreJSONObject(row["definition_snapshot"])
			plainHandler, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, jobID, jobpayload.PurposeExecutionHandlerParams, snapshot.RestoreJSONObject(definition["handlerParams"]))
			if err != nil {
				return fmt.Errorf("decrypt source execution %d definition: %w", entityID, err)
			}
			definition["handlerParams"] = plainHandler
			plainTrigger, _, err := jobpayload.DecryptJSONObject(r.jobPayloadKey, r.oldTenantId, jobID, jobpayload.PurposeTriggerParams, snapshot.RestoreJSONObject(row["trigger_params"]))
			if err != nil {
				return fmt.Errorf("decrypt source execution %d trigger: %w", entityID, err)
			}
			row["definition_snapshot"], row["trigger_params"] = definition, plainTrigger
		case "job_alert_rule":
			receivers := snapshot.RestoreStringSlice(row["receivers"])
			for index, stored := range receivers {
				plain, _, err := jobpayload.DecryptText(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeAlertRuleReceiver, stored)
				if err != nil {
					return fmt.Errorf("decrypt source alert rule %d: %w", entityID, err)
				}
				receivers[index] = plain
			}
			row["receivers"] = receivers
		case "job_alert_event":
			plain, _, err := jobpayload.DecryptText(r.jobPayloadKey, r.oldTenantId, entityID, jobpayload.PurposeAlertEventReceiver, snapshot.StringFromJSON(row["receiver"]))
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
			entityID := snapshot.RestoreInt64(row["id"])
			envelope, err := agentsecret.EncryptWithKeyring(r.agentSecretKeyring, r.newTenantId, entityID, agentsecret.PurposeCAPrivateKey, []byte(snapshot.StringFromJSON(row["private_key_ciphertext"])))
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
		entityID := snapshot.RestoreInt64(row["id"])
		switch table {
		case "admin_external_identity":
			payload := snapshot.RestoreJSONObject(row["snapshot"])
			if len(payload) == 0 {
				continue
			}
			sealed, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, systemservice.IdentityEmployeePurpose, payload)
			if err != nil {
				return err
			}
			row["snapshot"] = sealed
		case "admin_identity_source", "admin_identity_sync_run", "notification_channel", "notification_delivery":
			column, purpose := "settings", notificationchannel.NotificationChannelPurpose
			if table == "admin_identity_source" {
				purpose = systemservice.IdentityConfigPurpose
			}
			if table == "admin_identity_sync_run" {
				column, purpose = "snapshot", systemservice.IdentitySnapshotPurpose
			}
			if table == "notification_delivery" {
				column, purpose = "payload", notificationchannel.NotificationPayloadPurpose
			}
			encrypted, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, purpose, snapshot.RestoreJSONObject(row[column]))
			if err != nil {
				return err
			}
			row[column] = encrypted
		case "job_definition":
			encrypted, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeJobHandlerParams, snapshot.RestoreJSONObject(row["handler_params"]))
			if err != nil {
				return err
			}
			row["handler_params"] = encrypted
		case "job_execution":
			jobID := snapshot.RestoreInt64(row["job_id"])
			definition := snapshot.RestoreJSONObject(row["definition_snapshot"])
			encryptedHandler, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, jobID, jobpayload.PurposeExecutionHandlerParams, snapshot.RestoreJSONObject(definition["handlerParams"]))
			if err != nil {
				return err
			}
			definition["handlerParams"] = encryptedHandler
			encryptedTrigger, err := jobpayload.EncryptJSONObject(r.jobPayloadKey, r.newTenantId, jobID, jobpayload.PurposeTriggerParams, snapshot.RestoreJSONObject(row["trigger_params"]))
			if err != nil {
				return err
			}
			row["definition_snapshot"], row["trigger_params"] = definition, encryptedTrigger
		case "job_alert_rule":
			receivers := snapshot.RestoreStringSlice(row["receivers"])
			for index, receiver := range receivers {
				encrypted, err := jobpayload.EncryptText(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeAlertRuleReceiver, receiver)
				if err != nil {
					return err
				}
				receivers[index] = encrypted
			}
			row["receivers"] = receivers
		case "job_alert_event":
			plainReceiver := snapshot.StringFromJSON(row["receiver"])
			encrypted, err := jobpayload.EncryptText(r.jobPayloadKey, r.newTenantId, entityID, jobpayload.PurposeAlertEventReceiver, plainReceiver)
			if err != nil {
				return err
			}
			row["receiver"] = encrypted
			ruleID := snapshot.RestoreInt64(row["rule_id"])
			channel := snapshot.StringFromJSON(row["channel"])
			fingerprint, err := jobpayload.AlertReceiverFingerprint(r.jobPayloadKey, r.newTenantId, ruleID, channel, plainReceiver)
			if err != nil {
				return err
			}
			payload := snapshot.RestoreJSONObject(row["payload"])
			payload["receiverFingerprint"] = fingerprint
			row["payload"] = payload
			row["dedupe_key"] = fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s",
				snapshot.RestoreInt64(row["execution_id"]), snapshot.StringFromJSON(row["event_type"]), ruleID, fingerprint)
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

func (r *tenantRestoreRewriter) lookupReference(table string, value interface{}) (interface{}, bool) {
	if snapshot.IsZeroRestoreRef(value) {
		return nil, false
	}
	key, ok := snapshot.RestoreRefKey(value)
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

func restoreIdValue(oldValue interface{}, newId int64) interface{} {
	switch oldValue.(type) {
	case string:
		return strconv.FormatInt(newId, 10)
	default:
		return newId
	}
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
