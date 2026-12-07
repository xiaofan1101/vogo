package system

import (
	"context"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/i18n"
	"vogo/internal/infra/objectstore"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/envelope"
	"vogo/internal/tenancy"
	"vogo/utility"
)

const (
	// storageCredentialRefPrefix 写在附件定位快照里，下载和删除据此找到上传时使用的存储配置。
	storageCredentialRefPrefix = "storage:"
	storageSecretPurpose       = "sys_storage_config.secret"
	storageSecretTenant        = "platform"
	defaultStorageRegion       = "us-east-1"
)

func init() {
	envelope.RegisterField(envelope.Field{Table: "public.sys_storage_config", Column: "secret_cipher", Platform: true})
}

// storageConfig 是一套存储配置；SecretKey 为解密后的值，只在服务端使用。
type storageConfig struct {
	Id            int64
	Name          string
	Driver        string
	LocalPath     string
	Endpoint      string
	Bucket        string
	Region        string
	PublicBaseUrl string
	AccessKey     string
	SecretKey     string
	IsDefault     bool
	Status        int
	InUse         bool
}

type storageConfigRow struct {
	Id            int64  `json:"id"`
	Name          string `json:"name"`
	Driver        string `json:"driver"`
	LocalPath     string `json:"local_path"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	PublicBaseUrl string `json:"public_base_url"`
	AccessKey     string `json:"access_key"`
	SecretCipher  string `json:"secret_cipher"`
	IsDefault     bool   `json:"is_default"`
	Status        int    `json:"status"`
	InUse         bool   `json:"in_use"`
	Remark        string `json:"remark"`
	UpdatedAt     string `json:"updated_at"`
}

type sStorageConfig struct{}

var storageConfigService = &sStorageConfig{}

// StorageConfig 是平台维护的附件存储配置，只有平台租户可以管理。
func StorageConfig() *sStorageConfig {
	return storageConfigService
}

func storageCredentialRef(id int64) string {
	return storageCredentialRefPrefix + strconv.FormatInt(id, 10)
}

func storageConfigIdFromRef(ref string) (int64, bool) {
	value, found := strings.CutPrefix(strings.TrimSpace(ref), storageCredentialRefPrefix)
	id, err := strconv.ParseInt(value, 10, 64)
	return id, found && err == nil && id > 0
}

func ensurePlatformStorageAccess(ctx context.Context) error {
	if bizctx.TenantID(ctx) != consts.DefaultTenantId {
		return NewProtectedPlatformPermissionError()
	}
	return nil
}

func decodeStorageConfig(ctx context.Context, row storageConfigRow) (storageConfig, error) {
	config := storageConfig{
		Id: row.Id, Name: row.Name, Driver: row.Driver, LocalPath: row.LocalPath, Endpoint: row.Endpoint,
		Bucket: row.Bucket, Region: row.Region, PublicBaseUrl: row.PublicBaseUrl, AccessKey: row.AccessKey,
		IsDefault: row.IsDefault, Status: row.Status, InUse: row.InUse,
	}
	if row.SecretCipher == "" {
		return config, nil
	}
	secret, err := envelope.DecryptText(ctx, storageSecretTenant, row.Id, storageSecretPurpose, row.SecretCipher)
	if err != nil {
		return storageConfig{}, err
	}
	config.SecretKey = secret
	return config, nil
}

// loadStorageConfigTx 锁住配置行后读取，供编辑、删除、设默认使用，与上传记录「已使用」互斥。
func loadStorageConfigTx(ctx context.Context, tx gdb.TX, id int64) (storageConfig, error) {
	var row storageConfigRow
	if err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).LockUpdate().Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return storageConfig{}, err
	}
	if row.Id == 0 {
		return storageConfig{}, inputerror.Invalid("storage.not_found")
	}
	return decodeStorageConfig(ctx, row)
}

// loadStorageConfig 在调用方事务之外读取存储配置；停用的配置仍可读取，已有附件需要继续下载和删除。
func loadStorageConfig(ctx context.Context, id int64) (storageConfig, error) {
	var row storageConfigRow
	if err := dbmodel.Public(ctx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return storageConfig{}, err
	}
	if row.Id == 0 {
		return storageConfig{}, inputerror.Invalid("storage.attachment_config_not_found")
	}
	return decodeStorageConfig(ctx, row)
}

// defaultStorageConfig 返回新上传使用的默认配置。
func defaultStorageConfig(ctx context.Context) (storageConfig, error) {
	var row storageConfigRow
	if err := dbmodel.Public(ctx, dao.SysStorageConfig).Where(do.SysStorageConfig{IsDefault: true, Status: consts.StatusEnabled}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return storageConfig{}, err
	}
	if row.Id == 0 {
		return storageConfig{}, inputerror.Invalid("storage.default_missing")
	}
	return decodeStorageConfig(ctx, row)
}

// markStorageConfigInUseTx 记录配置已有附件或备份使用；之后不能删除，也不能改存储位置。
// 上传在事务外写文件，记录前锁住配置行并确认它仍存在、存储位置没变，否则这次上传失败。
func markStorageConfigInUseTx(ctx context.Context, tx gdb.TX, used storageConfig) error {
	var row storageConfigRow
	if err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: used.Id}).LockUpdate().Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if row.Id == 0 || !sameStorageLocation(row.Driver, row.LocalPath, row.Endpoint, row.Bucket, row.Region, used) {
		return inputerror.Invalid("storage.changed_during_upload")
	}
	if row.InUse {
		return nil
	}
	_, err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: used.Id}).Data(do.SysStorageConfig{InUse: true}).Update()
	return err
}

// storageConfigCandidate 是按提交内容修改后的配置；未填写密钥时沿用已保存的密钥。
func storageConfigCandidate(current storageConfig, in model.StorageConfigEditInput) storageConfig {
	candidate := current
	candidate.Driver, candidate.LocalPath, candidate.Endpoint = in.Driver, in.LocalPath, in.Endpoint
	candidate.Bucket, candidate.Region, candidate.AccessKey = in.Bucket, in.Region, in.AccessKey
	if in.SecretKey != "" {
		candidate.SecretKey = in.SecretKey
	}
	return candidate
}

func sameStorageLocation(driver, localPath, endpoint, bucket, region string, config storageConfig) bool {
	return driver == config.Driver && localPath == config.LocalPath && endpoint == config.Endpoint &&
		bucket == config.Bucket && region == config.Region
}

// List 返回全部存储配置，不包含 SecretKey。
func (s *sStorageConfig) List(ctx context.Context) ([]model.StorageConfigItem, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return nil, err
	}
	var rows []storageConfigRow
	if err := dbmodel.Public(ctx, dao.SysStorageConfig).OrderDesc("is_default").OrderAsc("id").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.StorageConfigItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.StorageConfigItem{
			Id: row.Id, Name: row.Name, Driver: row.Driver, LocalPath: row.LocalPath, Endpoint: row.Endpoint,
			Bucket: row.Bucket, Region: row.Region, PublicBaseUrl: row.PublicBaseUrl, AccessKey: row.AccessKey,
			HasSecret: row.SecretCipher != "", IsDefault: row.IsDefault, Status: row.Status, InUse: row.InUse,
			Remark: row.Remark, UpdatedAt: row.UpdatedAt,
		})
	}
	return items, nil
}

// Edit 新建或修改存储配置；SecretKey 留空时保留已保存的密钥。
func (s *sStorageConfig) Edit(ctx context.Context, in model.StorageConfigEditInput) (int64, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return 0, err
	}
	in = normalizeStorageConfigInput(in)
	if err := validateStorageConfigInput(in); err != nil {
		return 0, err
	}
	// 默认配置决定所有新上传：保存前在事务外先用新设置测试连通性。
	probedDefault := false
	if in.Id > 0 {
		current, err := loadStorageConfig(ctx, in.Id)
		if err != nil {
			return 0, err
		}
		if current.IsDefault {
			if err := probeStorage(ctx, storageConfigCandidate(current, in)); err != nil {
				return 0, storageConnectivityError(ctx, err)
			}
			probedDefault = true
		}
	}
	id := in.Id
	userId := bizctx.UserID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		secretKey := in.SecretKey
		if id > 0 {
			current, err := loadStorageConfigTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if current.IsDefault && !probedDefault {
				return inputerror.Invalid("storage.just_set_default")
			}
			if in.Status != consts.StatusEnabled {
				if err := rejectBackupStorageInUseTx(ctx, tx, id, "storage.backup_target_cannot_disable"); err != nil {
					return err
				}
			}
			if err := validateStorageConfigChange(current, in); err != nil {
				return err
			}
			if secretKey == "" {
				secretKey = current.SecretKey
			}
		} else {
			id = utility.GenID()
		}
		if objectstore.Rules(in.Driver).KeysRequired && (in.AccessKey == "" || secretKey == "") {
			return inputerror.Invalid("storage.keys_required", i18n.Params{"driver": strings.ToUpper(in.Driver)})
		}
		cipher, err := encryptStorageSecret(ctx, id, secretKey)
		if err != nil {
			return err
		}
		data := do.SysStorageConfig{
			Name: in.Name, Driver: in.Driver, LocalPath: in.LocalPath, Endpoint: in.Endpoint, Bucket: in.Bucket,
			Region: in.Region, PublicBaseUrl: in.PublicBaseUrl, AccessKey: in.AccessKey, SecretCipher: cipher,
			Status: in.Status, Remark: in.Remark, UpdatedBy: userId,
		}
		if in.Id > 0 {
			return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Data(data).Update())
		}
		data.Id, data.CreatedBy = id, userId
		_, err = dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Data(data).Insert()
		return err
	})
	return id, err
}

// SetDefault 指定新上传使用的配置：只能选择启用的配置，并且要先通过连通性测试。
func (s *sStorageConfig) SetDefault(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	probed, err := loadStorageConfig(ctx, id)
	if err != nil {
		return err
	}
	if probed.Status != consts.StatusEnabled {
		return inputerror.Invalid("storage.disabled_cannot_be_default")
	}
	if err := probeStorage(ctx, probed); err != nil {
		return storageConnectivityError(ctx, err)
	}
	return tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if config.Status != consts.StatusEnabled {
			return inputerror.Invalid("storage.disabled_cannot_be_default")
		}
		migrating, err := dbmodel.PublicTX(ctx, tx, dao.SysStorageMigration).
			Where(do.SysStorageMigration{SourceConfigId: id, Status: storageMigrationRunning}).Count()
		if err != nil {
			return err
		}
		if migrating > 0 {
			return inputerror.Invalid("storage.migrating_cannot_be_default")
		}
		if !sameStorageLocation(config.Driver, config.LocalPath, config.Endpoint, config.Bucket, config.Region, probed) ||
			config.AccessKey != probed.AccessKey || config.SecretKey != probed.SecretKey {
			return inputerror.Invalid("storage.changed_during_default_test")
		}
		if _, err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{IsDefault: true}).Data(do.SysStorageConfig{IsDefault: false}).Update(); err != nil {
			return err
		}
		return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Data(do.SysStorageConfig{IsDefault: true, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
}

// Delete 删除从未被附件或备份使用的非默认配置；已使用的配置只能停用。正被选为备份存放位置的配置不能删除。
func (s *sStorageConfig) Delete(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if config.IsDefault {
			return inputerror.Invalid("storage.default_cannot_delete")
		}
		if config.InUse {
			return inputerror.Invalid("storage.in_use_cannot_delete")
		}
		if err := rejectBackupStorageInUseTx(ctx, tx, id, "storage.backup_target_cannot_delete"); err != nil {
			return err
		}
		return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Delete())
	})
}

// Test 写入并删除一个探测文件，确认配置可用。
func (s *sStorageConfig) Test(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	config, err := loadStorageConfig(ctx, id)
	if err != nil {
		return err
	}
	return probeStorage(ctx, config)
}

func encryptStorageSecret(ctx context.Context, id int64, secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	return envelope.EncryptText(ctx, storageSecretTenant, id, storageSecretPurpose, secret)
}

func normalizeStorageConfigInput(in model.StorageConfigEditInput) model.StorageConfigEditInput {
	trim := strings.TrimSpace
	in.Name, in.Driver, in.LocalPath = trim(in.Name), strings.ToLower(trim(in.Driver)), trim(in.LocalPath)
	in.Endpoint, in.Bucket, in.Region = strings.TrimRight(trim(in.Endpoint), "/"), trim(in.Bucket), trim(in.Region)
	in.PublicBaseUrl, in.AccessKey, in.SecretKey, in.Remark = trim(in.PublicBaseUrl), trim(in.AccessKey), trim(in.SecretKey), trim(in.Remark)
	if in.Driver != "local" && in.Region == "" && !objectstore.Rules(in.Driver).RegionRequired {
		in.Region = defaultStorageRegion
	}
	if in.Driver == "local" {
		in.Endpoint, in.Bucket, in.Region, in.PublicBaseUrl, in.AccessKey, in.SecretKey = "", "", "", "", "", ""
	} else {
		in.LocalPath = ""
	}
	return in
}

func validateStorageConfigInput(in model.StorageConfigEditInput) error {
	if in.Name == "" || len([]rune(in.Name)) > 64 {
		return inputerror.Invalid("storage.name_invalid")
	}
	if in.Status != consts.StatusEnabled && in.Status != 2 {
		return inputerror.Invalid("storage.status_invalid")
	}
	switch {
	case in.Driver == "local":
		if in.LocalPath == "" {
			return inputerror.Invalid("storage.local_path_missing")
		}
		// 本地存储只能放在数据目录的 upload/ 下：填相对它的子目录，不能是绝对路径或用 .. 跳出去。
		if !filepath.IsLocal(in.LocalPath) {
			return inputerror.Invalid("storage.local_path_outside_data_dir")
		}
		return nil
	case objectstore.IsDriver(in.Driver):
		if !isWebAddress(in.Endpoint) {
			return inputerror.Invalid("storage.endpoint_invalid")
		}
		if in.Bucket == "" {
			return inputerror.Invalid("storage.bucket_required")
		}
		if in.Region == "" && objectstore.Rules(in.Driver).RegionRequired {
			return inputerror.Invalid("storage.region_required", i18n.Params{"driver": strings.ToUpper(in.Driver)})
		}
		if in.PublicBaseUrl != "" && !isWebAddress(in.PublicBaseUrl) {
			return inputerror.Invalid("storage.public_base_url_invalid")
		}
		return nil
	default:
		return inputerror.Invalid("storage.driver_invalid")
	}
}

// validateStorageConfigChange 已有附件的配置只能改名称、状态、凭据和公开域名，存储位置不能变。
func validateStorageConfigChange(current storageConfig, in model.StorageConfigEditInput) error {
	if current.IsDefault && in.Status != consts.StatusEnabled {
		return inputerror.Invalid("storage.default_cannot_disable")
	}
	if current.InUse && !sameStorageLocation(in.Driver, in.LocalPath, in.Endpoint, in.Bucket, in.Region, current) {
		return inputerror.Invalid("storage.location_locked")
	}
	return nil
}

func isWebAddress(value string) bool {
	address, err := url.Parse(value)
	return err == nil && (address.Scheme == "http" || address.Scheme == "https") && address.Host != ""
}
