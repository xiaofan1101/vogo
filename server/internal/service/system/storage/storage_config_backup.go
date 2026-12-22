package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
)

// BackupStorageTarget 是租户备份和数据导出使用的一套对象存储；SecretKey 是解密后的值，只在服务端使用。
type BackupStorageTarget struct {
	Id        int64
	Driver    string
	Endpoint  string
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
	config    systemattachment.StorageConfig
}

// backupObjectStorageDrivers 是能作为备份存放位置的存储类型；本地目录不用存储配置表示。
var backupObjectStorageDrivers = objectstore.Drivers

// probeBackupStorage 是选备份存放位置时的连通性测试（写入并删除一个探测文件）；测试替换。
var probeBackupStorage = probeStorage

func init() {
	systemconfig.SetBackupStorageGuard(backupStorageGuard{})
}

// LoadBackupStorageTarget 读取一套存储配置供备份使用；停用的也能读，已有的备份要继续下载和清理。
func LoadBackupStorageTarget(ctx context.Context, id int64) (BackupStorageTarget, error) {
	config, err := systemattachment.LoadStorageConfig(ctx, id)
	if err != nil {
		return BackupStorageTarget{}, err
	}
	region := config.Region
	if region == "" {
		region = defaultStorageRegion
	}
	return BackupStorageTarget{
		Id: config.Id, Driver: config.Driver, Endpoint: config.Endpoint, Bucket: config.Bucket, Region: region,
		AccessKey: config.AccessKey, SecretKey: config.SecretKey, config: config,
	}, nil
}

// MarkBackupStorageInUseTx 在创建备份记录的事务里把存储配置标记为已使用：之后不能删除，也不能改存储位置；
// 配置在读取后被删除或改了位置时这次创建失败。
func MarkBackupStorageInUseTx(ctx context.Context, tx gdb.TX, target BackupStorageTarget) error {
	return systemattachment.MarkStorageConfigInUseTx(ctx, tx, target.config)
}

// backupStorageGuard 实现 systemconfig.BackupStorageGuard。
type backupStorageGuard struct{}

func (backupStorageGuard) Probe(ctx context.Context, id int64) (string, error) {
	var row systemattachment.StorageConfigRow
	if err := pgmodel.Public(ctx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	if err := checkBackupStorageCandidate(row); err != nil {
		return "", err
	}
	config, err := systemattachment.DecodeStorageConfig(ctx, row)
	if err != nil {
		return "", err
	}
	if err := probeBackupStorage(ctx, config); err != nil {
		return "", storageConnectivityError(ctx, err)
	}
	return backupStorageFingerprint(config), nil
}

func (backupStorageGuard) CheckTx(ctx context.Context, tx gdb.TX, id int64, fingerprint string) error {
	var row systemattachment.StorageConfigRow
	if err := pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).LockShared().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if err := checkBackupStorageCandidate(row); err != nil {
		return err
	}
	config, err := systemattachment.DecodeStorageConfig(ctx, row)
	if err != nil {
		return err
	}
	if backupStorageFingerprint(config) != fingerprint {
		return inputerror.Invalid("storage.backup_changed_during_test")
	}
	return nil
}

// checkBackupStorageCandidate 只允许选存在、启用的对象存储配置。
func checkBackupStorageCandidate(row systemattachment.StorageConfigRow) error {
	switch {
	case row.Id == 0:
		return inputerror.Invalid("storage.backup_not_found")
	case row.Status != consts.StatusEnabled:
		return inputerror.Invalid("storage.backup_disabled")
	case !slices.Contains(backupObjectStorageDrivers, row.Driver):
		return inputerror.Invalid("storage.backup_object_only")
	}
	return nil
}

// backupStorageFingerprint 是连通性测试所依据的存储位置和凭据的摘要，用来发现测试后配置又被改过。
func backupStorageFingerprint(config systemattachment.StorageConfig) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		config.Driver, config.Endpoint, config.Bucket, config.Region, config.AccessKey, config.SecretKey,
	}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// rejectBackupStorageInUseTx 在停用、删除存储配置的事务里（已锁住配置行）拒绝正被选为租户备份存放位置的配置。
// 选存放位置的保存事务也锁这一行再核对，两边谁后执行谁看到对方已提交的结果。
// key 是拒绝时的提示编码（停用、删除各一条）。
func rejectBackupStorageInUseTx(ctx context.Context, tx gdb.TX, id int64, key string) error {
	selected, err := configSvc.TenantBackupStorageConfigIdTx(ctx, tx)
	if err != nil {
		return err
	}
	if selected == id {
		return inputerror.Invalid(key)
	}
	return nil
}

var configSvc = systemconfig.New()
