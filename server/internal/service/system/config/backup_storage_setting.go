package config

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// TenantBackupStorageKey 是租户备份和数据导出的存放位置（平台级）：空表示只存服务器上的租户备份目录，
// 否则是平台「存储配置」里一个启用的对象存储配置的 ID，新文件同时上传到那里。
const TenantBackupStorageKey = "export.backupStorageConfigId"

// BackupStorageGuard 检查要选为备份存放位置的存储配置，由能解密凭据、测试连通性的 system 包注册。
type BackupStorageGuard interface {
	// Probe 在保存事务之外确认配置存在、启用、是对象存储并通过连通性测试，返回被测配置的指纹。
	Probe(ctx context.Context, id int64) (fingerprint string, err error)
	// CheckTx 在保存事务里锁住配置行再核对一次：仍然启用、仍是对象存储、指纹与测试时一致。
	// 停用、删除存储配置的事务也锁这一行，两边先后执行，后执行的一方看到先提交的结果。
	CheckTx(ctx context.Context, tx gdb.TX, id int64, fingerprint string) error
}

var backupStorageGuard BackupStorageGuard

// SetBackupStorageGuard 注册备份存放位置的检查；没有注册时不能选存储配置作为存放位置。
func SetBackupStorageGuard(guard BackupStorageGuard) {
	backupStorageGuard = guard
}

// pendingBackupStorage 是本次保存选中的、已通过连通性测试的存放位置，等保存事务里再核对。
type pendingBackupStorage struct {
	id          int64
	fingerprint string
}

// TenantBackupStorageConfigId 返回当前选中的备份存放位置；0 表示只存本地备份目录。
func (s *Service) TenantBackupStorageConfigId(ctx context.Context) (int64, error) {
	values, err := s.platformValues(ctx, []string{TenantBackupStorageKey})
	if err != nil {
		return 0, err
	}
	return parseBackupStorageId(values[TenantBackupStorageKey])
}

// TenantBackupStorageConfigIdTx 在调用方的平台事务里读取当前选中的备份存放位置。
func (s *Service) TenantBackupStorageConfigIdTx(ctx context.Context, tx gdb.TX) (int64, error) {
	value, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: TenantBackupStorageKey, Status: 1}).Value("value")
	if err != nil {
		return 0, err
	}
	return parseBackupStorageId(value.String())
}

func parseBackupStorageId(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, inputerror.Invalid("config.backup_storage_invalid")
	}
	return id, nil
}

// prepareBackupStorageSetting 本次保存选了存储配置时，在事务外先做连通性测试；选本地目录或没有改这一项时返回 nil。
func (s *Service) prepareBackupStorageSetting(ctx context.Context, tenant string, in model.ConfigUpdateInput) (*pendingBackupStorage, error) {
	value, submitted := in.Values[TenantBackupStorageKey]
	if tenant != consts.DefaultTenantId || !submitted || value == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return nil, inputerror.Invalid("config.backup_storage_required")
	}
	if backupStorageGuard == nil {
		return nil, inputerror.Invalid("config.backup_storage_unavailable")
	}
	fingerprint, err := backupStorageGuard.Probe(ctx, id)
	if err != nil {
		return nil, err
	}
	return &pendingBackupStorage{id: id, fingerprint: fingerprint}, nil
}
